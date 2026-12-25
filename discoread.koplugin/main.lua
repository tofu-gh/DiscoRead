--[[--
Discord status for KOReader.

Shows the book you are reading, its author, cover and your progress as your
Discord status. KOReader sends this to the DiscoRead helper on a computer where
Discord is open; the helper finds the cover and talks to Discord. Works the
same on Kobo, Kindle, PocketBook, BOOX and other Android readers, and Linux.
]]

local Device = require("device")
local InfoMessage = require("ui/widget/infomessage")
local UIManager = require("ui/uimanager")
local WidgetContainer = require("ui/widget/container/widgetcontainer")
local logger = require("logger")
local _ = require("gettext")
local T = require("ffi/util").template

local VERSION = "0.1.7"
local REPO = "tofu-gh/DiscoRead"
local UPDATE_CHECK_INTERVAL = 24 * 60 * 60

local SETTINGS_KEY = "discoread"
-- KOReader's own list of trusted certificate authorities.
local CA_FILE = "data/ca-bundle.crt"
local DEFAULT_PORT = 7732
local DISCOVERY_PORT = 7733
local DISCOVERY_SECONDS = 2
local QUIET_SECONDS = 4        -- wait for page turns to settle
local MIN_INTERVAL = 30        -- never send more often than this while reading
local REPEAT_INTERVAL = 300    -- resend unchanged progress this often
local MAX_COVER_UPLOAD = 1024 * 1024 -- larger covers are sent scaled down
local FAILURE_BACKOFF = 300    -- after an unreachable computer, stay quiet this long

local DiscoRead = WidgetContainer:extend{
    name = "discoread",
    is_doc_only = false,
}

function DiscoRead:init()
    self.settings = G_reader_settings:readSetting(SETTINGS_KEY, {})
    if self.settings.enabled == nil then self.settings.enabled = true end
    self.last_sent = 0
    self.last_percent = nil
    self.quiet_until = 0
    self.flush_scheduled = false
    self.flush = function()
        self.flush_scheduled = false
        self:sendProgress()
    end
    self.ui.menu:registerToMainMenu(self)
end

function DiscoRead:saveSettings()
    G_reader_settings:saveSetting(SETTINGS_KEY, self.settings)
end

function DiscoRead:isPaired()
    return self.settings.server ~= nil and self.settings.token ~= nil
end

local function notify(text, timeout)
    UIManager:show(InfoMessage:new{ text = text, timeout = timeout or 3 })
end

-- ── Menu ────────────────────────────────────────────────────────────────────

function DiscoRead:addToMainMenu(menu_items)
    menu_items.discoread = {
        text = _("Discord status"),
        sorting_hint = "tools",
        sub_item_table = {
            {
                text_func = function()
                    if self:isPaired() then
                        return T(_("Connected to %1"), self.settings.computer or self.settings.server)
                    end
                    return _("Connect to computer…")
                end,
                keep_menu_open = true,
                callback = function(touchmenu)
                    self.touchmenu = touchmenu
                    self:connect()
                end,
            },
            {
                text = _("Show reading on Discord"),
                enabled_func = function() return self:isPaired() end,
                checked_func = function() return self.settings.enabled end,
                callback = function()
                    self.settings.enabled = not self.settings.enabled
                    self:saveSettings()
                    if self.settings.enabled then
                        self:sendProgress(true)
                    else
                        self:clearPresence()
                    end
                end,
            },
            {
                text = _("Hide book title and author"),
                help_text = _("Show only \"Reading a book\" and your progress."),
                enabled_func = function() return self:isPaired() end,
                checked_func = function() return self.settings.hide_title end,
                callback = function()
                    self.settings.hide_title = not self.settings.hide_title
                    self:saveSettings()
                    self:sendProgress(true)
                end,
            },
            {
                text_func = function()
                    return self.settings.remote and _("Away-from-home address: set") or _("Away-from-home address…")
                end,
                help_text = _("Optional. Lets your status update when you read away from home, through Tailscale."),
                enabled_func = function() return self:isPaired() end,
                keep_menu_open = true,
                callback = function(touchmenu) self:askRemote(touchmenu) end,
            },
            {
                text = _("Disconnect"),
                enabled_func = function() return self:isPaired() end,
                keep_menu_open = true,
                callback = function(touchmenu)
                    self:clearPresence()
                    self.settings.server, self.settings.token, self.settings.computer = nil, nil, nil
                    self.settings.remote, self.settings.active = nil, nil
                    self:saveSettings()
                    touchmenu:updateItems()
                    notify(_("Disconnected. Your Discord status will no longer change."))
                end,
            },
            {
                text = T(_("Check for updates (version %1)"), VERSION),
                keep_menu_open = true,
                callback = function() self:checkForUpdate(true) end,
            },
            {
                text = _("Check for updates automatically"),
                help_text = _("Once a day, when Wi‑Fi is already on."),
                checked_func = function() return self.settings.auto_update ~= false end,
                callback = function()
                    self.settings.auto_update = self.settings.auto_update == false
                    self:saveSettings()
                end,
            },
            {
                text = _("Help"),
                keep_menu_open = true,
                callback = function()
                    notify(_([[1. On a computer where Discord is open, run the DiscoRead helper.
2. Make sure this device is on the same Wi‑Fi.
3. Tap "Connect to computer…" and type the 4-digit code the helper shows.

If the computer is not found, type the address the helper shows instead.]]), 15)
                end,
            },
        },
    }
end

-- ── Pairing ─────────────────────────────────────────────────────────────────

function DiscoRead:connect()
    local ok, NetworkMgr = pcall(require, "ui/network/manager")
    if ok and NetworkMgr.runWhenOnline then
        -- The user asked for this, so turning Wi‑Fi on is welcome here.
        NetworkMgr:runWhenOnline(function() self:chooseConnection() end)
    else
        self:chooseConnection()
    end
end

function DiscoRead:chooseConnection()
    local ButtonDialog = require("ui/widget/buttondialog")
    local dialog
    local function choose(fn)
        return function()
            UIManager:close(dialog)
            fn()
        end
    end
    dialog = ButtonDialog:new{
        title = _("How should KOReader find your computer?"),
        buttons = {
            {{ text = _("Search this Wi‑Fi"), callback = choose(function() self:searchComputers() end) }},
            {{ text = _("Type its IP address"), callback = choose(function() self:askAddress("ip") end) }},
            {{ text = _("Type its Tailscale address"), callback = choose(function() self:askAddress("tailscale") end) }},
        },
    }
    UIManager:show(dialog)
end

function DiscoRead:searchComputers()
    local searching = InfoMessage:new{ text = _("Looking for DiscoRead on your network…") }
    UIManager:show(searching)
    UIManager:forceRePaint()
    local found = self:discover()
    UIManager:close(searching)

    if #found == 1 then
        self:askCode(found[1])
    elseif #found > 1 then
        local ButtonDialog = require("ui/widget/buttondialog")
        local dialog
        local buttons = {}
        for _i, computer in ipairs(found) do
            buttons[#buttons + 1] = {{
                text = computer.name,
                callback = function()
                    UIManager:close(dialog)
                    self:askCode(computer)
                end,
            }}
        end
        buttons[#buttons + 1] = {{
            text = _("Type its IP address…"),
            callback = function()
                UIManager:close(dialog)
                self:askAddress("ip")
            end,
        }}
        dialog = ButtonDialog:new{ title = _("Choose your computer"), buttons = buttons }
        UIManager:show(dialog)
    else
        self:askAddress("ip", _("No computer found on this Wi‑Fi. Type the address the DiscoRead helper window shows, such as 192.168.1.20"))
    end
end

-- Broadcast "DISCOREAD?" and collect replies for a couple of seconds.
function DiscoRead:discover()
    local socket = require("socket")
    local found, seen = {}, {}
    local udp = socket.udp()
    if not udp then return found end
    udp:setsockname("*", 0)
    udp:setoption("broadcast", true)
    udp:settimeout(0.25)
    local started = socket.gettime()
    local sends = 0
    while socket.gettime() - started < DISCOVERY_SECONDS do
        if sends == 0 or (sends == 1 and socket.gettime() - started > DISCOVERY_SECONDS / 2) then
            udp:sendto("DISCOREAD?", "255.255.255.255", DISCOVERY_PORT)
            sends = sends + 1
        end
        local data, ip = udp:receivefrom()
        if data and ip and not seen[ip] then
            local port, name = data:match("^DISCOREAD 1 (%d+) (.+)$")
            if port then
                seen[ip] = true
                found[#found + 1] = { server = "http://" .. ip .. ":" .. port, name = name }
            end
        end
    end
    udp:close()
    return found
end

local function normalizeAddress(text)
    text = (text or ""):gsub("^%s+", ""):gsub("%s+$", "")
    local scheme = text:match("^(https?)://") or "http"
    text = text:gsub("^https?://", ""):gsub("/.*$", "")
    if text == "" then return nil end
    -- Tailscale Funnel addresses are HTTPS on the standard port.
    if scheme == "http" and not text:find(":%d+$") then text = text .. ":" .. DEFAULT_PORT end
    return scheme .. "://" .. text
end

-- True for addresses that work from anywhere through Tailscale.
local function isTailscaleAddress(server)
    local host = (server or ""):gsub("^https?://", ""):gsub(":%d+$", ""):lower()
    local second = host:match("^100%.(%d+)%.%d+%.%d+$")
    if second and tonumber(second) >= 64 and tonumber(second) <= 127 then return true end
    return host:find("%.ts%.net$") ~= nil
end

function DiscoRead:askAddress(kind, description)
    local InputDialog = require("ui/widget/inputdialog")
    local tailscale = kind == "tailscale"
    local dialog
    dialog = InputDialog:new{
        title = tailscale and _("Tailscale address") or _("Computer IP address"),
        description = description or (tailscale
            and _("Your computer's Tailscale name or address, such as my-mac or 100.101.102.103. Tailscale must be running on this device too. To connect through Tailscale Funnel, connect on your home Wi‑Fi first.")
            or _("The address the DiscoRead helper window shows, such as 192.168.1.20")),
        input = "",
        buttons = {{
            { text = _("Cancel"), id = "close", callback = function() UIManager:close(dialog) end },
            {
                text = _("Next"),
                is_enter_default = true,
                callback = function()
                    local server = normalizeAddress(dialog:getInputText())
                    UIManager:close(dialog)
                    if not server then return end
                    local ok, _code, body = self:request(server, nil, "GET", "/healthcheck")
                    if ok and body and body.app == "discoread" then
                        self:askCode{ server = server, name = body.name or server }
                    else
                        notify(T(tailscale
                            and _("DiscoRead is not answering at %1. Is the helper running, and is Tailscale on here and on the computer?")
                            or _("DiscoRead is not answering at %1. Is the helper running, and on the same Wi‑Fi?"), server), 6)
                    end
                end,
            },
        }},
    }
    UIManager:show(dialog)
    dialog:onShowKeyboard()
end

function DiscoRead:askCode(computer)
    local InputDialog = require("ui/widget/inputdialog")
    local dialog
    dialog = InputDialog:new{
        title = T(_("Connect to %1"), computer.name),
        description = _("Type the 4-digit code shown by DiscoRead on that computer."),
        input_type = "number",
        buttons = {{
            { text = _("Cancel"), id = "close", callback = function() UIManager:close(dialog) end },
            {
                text = _("Connect"),
                is_enter_default = true,
                callback = function()
                    local code = dialog:getInputText()
                    UIManager:close(dialog)
                    self:pair(computer, code)
                end,
            },
        }},
    }
    UIManager:show(dialog)
    dialog:onShowKeyboard()
end

function DiscoRead:pair(computer, code)
    local ok, status, body = self:request(computer.server, nil, "POST", "/pair", {
        code = code,
        device = Device.model or "e-reader",
    })
    if ok and body and body.token then
        self.settings.server = computer.server
        self.settings.token = body.token
        self.settings.computer = body.name or computer.name
        self.settings.remote = body.remote ~= "" and body.remote or nil
        self.settings.active = nil
        self.settings.enabled = true
        self:saveSettings()
        self.quiet_until = 0
        if self.touchmenu then self.touchmenu:updateItems() end
        local function connected()
            notify(T(_("Connected to %1. Open a book to show it on Discord."), self.settings.computer))
            self:sendProgress(true)
        end
        if self.settings.remote or isTailscaleAddress(computer.server) then
            connected() -- already works away from home
        else
            self:askRemote(self.touchmenu, connected)
        end
    elseif status == 403 and body and body.error == "pairing_closed" then
        notify(_("Pairing isn't open on the computer right now. Open the DiscoRead window, or run DiscoRead with -code, then try again within 10 minutes."), 8)
    elseif status == 403 and body and body.error == "home_network_only" then
        notify(_("For safety, connect for the first time on the same Wi‑Fi as the computer, or over Tailscale. The away-from-home address only works after that."), 8)
    elseif status == 403 then
        notify(_("That code is not right. Check the code in the DiscoRead window and try again."), 5)
    else
        notify(T(_("Could not connect (%1)."), tostring(status)), 5)
    end
end

-- ── Home and away addresses ─────────────────────────────────────────────────

-- Addresses to try, the one that worked last time first.
function DiscoRead:addresses()
    local list = { self.settings.server }
    if self.settings.remote and self.settings.remote ~= self.settings.server then
        list[#list + 1] = self.settings.remote
    end
    if self.settings.active == self.settings.remote and #list == 2 then
        list[1], list[2] = list[2], list[1]
    end
    return list
end

-- Sends to the home or away address, whichever answers, and remembers it.
function DiscoRead:post(path, payload, raw)
    local status
    for _i, server in ipairs(self:addresses()) do
        local ok, code, body = self:request(server, self.settings.token, "POST", path, payload, raw)
        if code == 401 and type(body) == "table" and type(body.time) == "number" then
            -- Maybe only this device's clock is wrong: correct it and retry once.
            local offset = body.time - os.time()
            if math.abs(offset - (self.clock_offset or 0)) > 30 then
                self.clock_offset = offset
                ok, code, body = self:request(server, self.settings.token, "POST", path, payload, raw)
            end
        end
        if type(code) == "number" then
            if ok and self.settings.active ~= server then
                self.settings.active = server
                self:saveSettings()
            end
            return ok, code, body
        end
        status = code -- unreachable: try the other address
    end
    return false, status
end

-- Asks for the optional away-from-home address. With on_done, this is a
-- step of connecting, so the first button reads "Skip".
function DiscoRead:askRemote(touchmenu, on_done)
    local InputDialog = require("ui/widget/inputdialog")
    local dialog
    local function finish()
        if touchmenu then touchmenu:updateItems() end
        if on_done then on_done() end
    end
    dialog = InputDialog:new{
        title = _("Away from home (optional)"),
        description = _("To update your status when you read away from home, enter your computer's Tailscale address, such as my-mac:7732 or https://my-mac.tail1234.ts.net. You can add it later under Discord status."),
        input = self.settings.remote or "",
        buttons = {{
            {
                text = on_done and _("Skip") or _("Cancel"),
                id = "close",
                callback = function()
                    UIManager:close(dialog)
                    if on_done then on_done() end
                end,
            },
            {
                text = _("Save"),
                is_enter_default = true,
                callback = function()
                    local text = dialog:getInputText()
                    UIManager:close(dialog)
                    if text:match("^%s*$") then
                        if not on_done then
                            self.settings.remote, self.settings.active = nil, nil
                            self:saveSettings()
                        end
                        return finish()
                    end
                    local server = normalizeAddress(text)
                    local ok, _code, body = self:request(server, nil, "GET", "/healthcheck")
                    if ok and body and body.app == "discoread" then
                        self.settings.remote = server
                        self:saveSettings()
                        if not on_done then notify(_("Saved. DiscoRead answers at that address.")) end
                    else
                        -- Often expected: Tailscale may be off while at home.
                        self.settings.remote = server
                        self:saveSettings()
                        notify(T(_("Saved, but DiscoRead isn't answering at %1 right now. It will be tried whenever home isn't reachable."), server), 6)
                    end
                    finish()
                end,
            },
        }},
    }
    UIManager:show(dialog)
    dialog:onShowKeyboard()
end

-- ── Transport ───────────────────────────────────────────────────────────────

function DiscoRead:isOnline()
    local ok, NetworkMgr = pcall(require, "ui/network/manager")
    if not ok then return true end
    -- Never turn Wi‑Fi on or prompt for it just for a status update.
    for _i, method in ipairs({ "isOnline", "isConnected" }) do
        if type(NetworkMgr[method]) == "function" then
            local called, online = pcall(NetworkMgr[method], NetworkMgr)
            if called then return online end
        end
    end
    return true
end

-- Certificate checking for HTTPS, or nil when KOReader has no certificate
-- list to check against. Callers then refuse to use HTTPS at all.
function DiscoRead:tlsParams()
    local cafile = self.cafile or CA_FILE
    local f = io.open(cafile, "r")
    if not f then return nil end
    f:close()
    return { verify = "peer", cafile = cafile }
end

-- Proof that this device is paired, without sending its key: an HMAC of the
-- request, keyed with sha256(token). Falls back to sending the token on
-- KOReader builds without ffi/sha2.
local function authorization(token, method, path, body, now)
    local ok, sha2 = pcall(require, "ffi/sha2")
    if not ok or type(sha2) ~= "table" or not sha2.hmac or not sha2.sha256 then
        return "Bearer " .. token
    end
    local ts = tostring(now)
    local key = sha2.sha256(token)
    local sig = sha2.hmac(sha2.sha256, key, ts .. "\n" .. method .. "\n" .. path .. "\n" .. (body or ""))
    return "DiscoRead-HMAC ts=" .. ts .. ",sig=" .. sig
end

-- Returns ok, status code, decoded JSON body.
function DiscoRead:request(server, token, method, path, payload, raw)
    local https = server:find("^https://") ~= nil
    local tls = https and self:tlsParams()
    if https and not tls then
        logger.warn("DiscoRead: no certificate list, so HTTPS is not used:", server)
        return false, "no certificate list"
    end
    local http = https and require("ssl.https") or require("socket.http")
    local ltn12 = require("ltn12")
    local socketutil = require("socketutil")
    local JSON = require("json")

    local body = raw or (payload and JSON.encode(payload)) or nil
    local headers = { ["Accept"] = "application/json" }
    if body then
        headers["Content-Type"] = raw and "application/octet-stream" or "application/json"
        headers["Content-Length"] = tostring(#body)
    end
    if token then
        -- E-reader clocks are often off: use the offset learned from the helper.
        -- The helper checks the signature against the path without its query.
        headers["Authorization"] = authorization(token, method, path:gsub("%?.*$", ""), body,
            os.time() + (self.clock_offset or 0))
    end

    local chunks = {}
    local req = {
        url = server .. path,
        method = method,
        headers = headers,
        source = body and ltn12.source.string(body) or nil,
        sink = ltn12.sink.table(chunks),
    }
    if tls then
        req.verify, req.cafile = tls.verify, tls.cafile
    end
    socketutil:set_timeout(2, 3)
    local ok, _r, code = pcall(http.request, req)
    socketutil:reset_timeout()

    if not ok or type(code) ~= "number" then
        logger.dbg("DiscoRead: request failed:", _r, code)
        return false, code
    end
    local decoded
    local text = table.concat(chunks)
    if text ~= "" then
        local parsed, value = pcall(JSON.decode, text)
        if parsed then decoded = value end
    end
    return code >= 200 and code < 300, code, decoded
end

-- ── Book state ──────────────────────────────────────────────────────────────

function DiscoRead:currentPercent()
    local reader = self.ui.paging or self.ui.rolling
    if not reader or not reader.getLastPercent then return nil end
    local ok, percent = pcall(reader.getLastPercent, reader)
    if ok and type(percent) == "number" then
        return math.floor(percent * 10000 + 0.5) / 10000
    end
end

local function findISBN(identifiers)
    if type(identifiers) ~= "string" then return nil end
    local compact = identifiers:gsub("[%s%-]", "")
    return compact:match("97[89]%d%d%d%d%d%d%d%d%d%d")
        or compact:match("[Ii][Ss][Bb][Nn]:?(%d%d%d%d%d%d%d%d%d[%dXx])")
end

function DiscoRead:bookPayload()
    local document = self.ui.document
    if not document or not document.file then return nil end

    local book = self.ui.doc_settings and self.ui.doc_settings:readSetting("partial_md5_checksum")
    if not book then
        local ok, util = pcall(require, "util")
        if ok and util.partialMD5 then book = util.partialMD5(document.file) end
    end

    local props = self.ui.doc_props
    if not props and document.getProps then
        local ok, result = pcall(document.getProps, document)
        props = ok and result or nil
    end
    props = props or {}
    local authors = {}
    if type(props.authors) == "string" then
        for name in props.authors:gmatch("[^\n]+") do
            authors[#authors + 1] = name
        end
    end
    local title = props.display_title or props.title
    if not title or title == "" then
        title = document.file:match("([^/]+)$"):gsub("%.[^.]+$", "")
    end

    return {
        book = book or document.file,
        title = title,
        -- Omit an empty list: KOReader's JSON encoder writes {} for it.
        authors = #authors > 0 and authors or nil,
        isbn = findISBN(props.identifiers),
        percent = self:currentPercent(),
        hide_title = self.settings.hide_title or false,
    }
end

-- ── Sending ─────────────────────────────────────────────────────────────────

function DiscoRead:sendProgress(force)
    if not self.settings.enabled or not self:isPaired() or not self.ui.document then return end
    local now = os.time()
    if now < self.quiet_until or not self:isOnline() then return end

    local payload = self:bookPayload()
    if not payload then return end
    if not force and payload.percent == self.last_percent and now - self.last_sent < REPEAT_INTERVAL then
        return
    end

    local ok, status, reply = self:post("/presence", payload)
    if ok then
        self.last_sent = now
        self.last_percent = payload.percent
        if type(reply) == "table" and reply.want_cover == true then
            UIManager:nextTick(function() self:sendCover(payload.book) end)
        end
    elseif status == 401 then
        -- The helper forgot this device: stop until the user connects again.
        self.settings.token = nil
        self:saveSettings()
        notify(_("DiscoRead no longer recognises this device. Connect to the computer again."), 5)
    else
        logger.info("DiscoRead: computer unavailable, pausing updates:", status)
        self.quiet_until = now + FAILURE_BACKOFF
    end
end

function DiscoRead:scheduleSend()
    if not self.settings.enabled or not self:isPaired() or self.flush_scheduled then return end
    local wait = math.max(QUIET_SECONDS, MIN_INTERVAL - (os.time() - self.last_sent))
    self.flush_scheduled = true
    UIManager:scheduleIn(wait, self.flush)
end

function DiscoRead:clearPresence()
    UIManager:unschedule(self.flush)
    self.flush_scheduled = false
    if self.last_sent == 0 or not self:isPaired() or not self:isOnline() then return end
    local payload = self:bookPayload() or {}
    self:post("/presence/clear", { book = payload.book })
    self.last_sent = 0
    self.last_percent = nil
end

-- ── Covers from the book ────────────────────────────────────────────────────

-- The book's own cover, as image file bytes, or nil. EPUBs and similar give
-- their cover file as it is, in full colour. Other books, or covers over
-- 1 MB, are rendered and saved as a PNG of at most 600 pixels.
function DiscoRead:coverImage()
    local document = self.ui.document
    if not document then return nil end

    local ok, data = pcall(function()
        local cre = document._document
        if not (cre and cre.getCoverPageImageData) then return nil end
        local ffi = require("ffi")
        local ptr, size = cre:getCoverPageImageData()
        if ptr == nil or type(size) ~= "number" or size <= 0 then return nil end
        local bytes = ffi.string(ptr, size)
        pcall(ffi.cdef, "void free(void *ptr);")
        pcall(ffi.C.free, ptr)
        return bytes
    end)
    if ok and type(data) == "string" and #data <= MAX_COVER_UPLOAD then return data end

    local ok2, png = pcall(function()
        if not document.getCoverPageImage then return nil end
        local bb = document:getCoverPageImage()
        if not bb then return nil end
        local w, h = bb:getWidth(), bb:getHeight()
        local scale = math.min(1, 600 / math.max(w, h))
        if scale < 1 then
            local RenderImage = require("ui/renderimage")
            local scaled = RenderImage:scaleBlitBuffer(bb, math.floor(w * scale), math.floor(h * scale))
            bb:free()
            bb = scaled
        end
        local DataStorage = require("datastorage")
        local path = DataStorage:getDataDir() .. "/cache/discoread-cover.png"
        pcall(require("libs/libkoreader-lfs").mkdir, DataStorage:getDataDir() .. "/cache")
        local written = false
        if bb.writeToFile then written = pcall(bb.writeToFile, bb, path, "png") end
        if not written and bb.writePNG then written = pcall(bb.writePNG, bb, path) end
        bb:free()
        if not written then return nil end
        local f = io.open(path, "rb")
        if not f then return nil end
        local bytes = f:read("*a")
        f:close()
        os.remove(path)
        return bytes
    end)
    if ok2 and type(png) == "string" and #png > 0 and #png <= MAX_COVER_UPLOAD then return png end
    return nil
end

-- Sends the cover once per book, when the helper asks for it: only helpers
-- with a public Tailscale Funnel address do, since Discord must fetch it.
function DiscoRead:sendCover(book)
    self.covers_sent = self.covers_sent or {}
    if not book or self.covers_sent[book] or self.settings.hide_title then return end
    self.covers_sent[book] = true
    local data = self:coverImage()
    if not data then return end
    local escaped = tostring(book):gsub("[^%w%-%._~]", function(c) return string.format("%%%02X", c:byte()) end)
    local ok, status = self:post("/cover?book=" .. escaped, nil, data)
    if not ok then logger.info("DiscoRead: cover not sent:", status) end
end

-- ── Updates ─────────────────────────────────────────────────────────────────

local function versionParts(v)
    local parts = {}
    for n in tostring(v):gsub("^v", ""):gsub("[-+].*$", ""):gmatch("%d+") do
        parts[#parts + 1] = tonumber(n)
    end
    return parts
end

-- True when version a is newer than version b.
local function isNewer(a, b)
    local x, y = versionParts(a), versionParts(b)
    for i = 1, math.max(#x, #y) do
        local p, q = x[i] or 0, y[i] or 0
        if p ~= q then return p > q end
    end
    return false
end
DiscoRead.isNewer = isNewer -- for tests

-- GET over HTTPS, following redirects. Returns the body, or nil and a reason.
function DiscoRead:fetch(url)
    local tls = self:tlsParams()
    if not tls then return nil, "this KOReader can't check secure connections" end
    if not url:find("^https://") then return nil, "not a secure address" end
    local https = require("ssl.https")
    local ltn12 = require("ltn12")
    local socketutil = require("socketutil")
    for _hop = 1, 5 do
        local chunks = {}
        socketutil:set_timeout(10, 30)
        local ok, _r, code, headers = pcall(https.request, {
            url = url,
            method = "GET",
            redirect = false,
            verify = tls.verify,
            cafile = tls.cafile,
            headers = { ["User-Agent"] = "DiscoRead-KOReader/" .. VERSION },
            sink = ltn12.sink.table(chunks),
        })
        socketutil:reset_timeout()
        if not ok or type(code) ~= "number" then return nil, tostring(code or _r) end
        local location = headers and (headers.location or headers.Location)
        if code >= 300 and code < 400 and location then
            if not location:find("^https://") then return nil, "redirected off HTTPS" end
            url = location
        elseif code == 200 then
            return table.concat(chunks)
        else
            return nil, "HTTP " .. code
        end
    end
    return nil, "too many redirects"
end

function DiscoRead:fetchJSON(url)
    local body, err = self:fetch(url)
    if not body then return nil, err end
    local ok, value = pcall(require("json").decode, body)
    if ok and type(value) == "table" then return value end
    return nil, "unreadable reply"
end

-- The newest published release (betas included), or nil and a reason.
function DiscoRead:latestRelease()
    local releases, err = self:fetchJSON("https://api.github.com/repos/" .. REPO .. "/releases?per_page=10")
    if not releases then return nil, err end
    local best
    for _i, release in ipairs(releases) do
        if type(release) == "table" and not release.draft and type(release.tag_name) == "string"
                and (not best or isNewer(release.tag_name, best.tag_name)) then
            best = release
        end
    end
    if not best then return nil, "no releases" end
    return best
end

function DiscoRead:checkForUpdate(manual)
    if not manual then
        if self.settings.auto_update == false or not self:isOnline() then return end
        if os.time() - (self.settings.last_update_check or 0) < UPDATE_CHECK_INTERVAL then return end
    end
    local function check()
        self.settings.last_update_check = os.time()
        self:saveSettings()
        local release, err = self:latestRelease()
        if not release then
            if manual then notify(T(_("Couldn't check for updates (%1)."), tostring(err)), 5) end
            return
        end
        if not isNewer(release.tag_name, VERSION) then
            if manual then notify(T(_("DiscoRead is up to date (version %1)."), VERSION)) end
            return
        end
        local new_version = release.tag_name:gsub("^v", "")
        local ConfirmBox = require("ui/widget/confirmbox")
        UIManager:show(ConfirmBox:new{
            text = T(_("DiscoRead %1 is available. You have %2.\n\nUpdate the plugin now? Remember to update the helper on your computer too."), new_version, VERSION),
            ok_text = _("Update"),
            ok_callback = function() self:installUpdate(release.tag_name) end,
        })
    end
    if manual then
        local ok, NetworkMgr = pcall(require, "ui/network/manager")
        if ok and NetworkMgr.runWhenOnline then return NetworkMgr:runWhenOnline(check) end
    end
    check()
end

-- Replaces this plugin's files with the ones from release tag. Every file is
-- downloaded and checked before any is replaced.
function DiscoRead:installUpdate(tag)
    if type(tag) ~= "string" or not tag:match("^v%d+%.%d+%.%d+$") then
        return notify(_("The update's version number looked wrong, so nothing was changed."), 5)
    end
    local dir = self.path
    if not dir then
        return notify(_("Couldn't find the plugin's folder, so it wasn't updated."), 5)
    end
    local listing, err = self:fetchJSON("https://api.github.com/repos/" .. REPO .. "/contents/discoread.koplugin?ref=" .. tag)
    if not listing then
        return notify(T(_("Update failed: %1"), tostring(err)), 5)
    end
    local files = {}
    for _i, entry in ipairs(listing) do
        if type(entry) == "table" and entry.type == "file" and type(entry.name) == "string"
                and entry.name:match("^[%w_%-%.]+$") and not entry.name:match("^%.")
                and type(entry.download_url) == "string"
                and entry.download_url:find("^https://raw%.githubusercontent%.com/") then
            local body, fetch_err = self:fetch(entry.download_url)
            if not body then
                return notify(T(_("Update failed: %1"), tostring(fetch_err)), 5)
            end
            if entry.name:match("%.lua$") then
                local compiled, syntax_err = loadstring(body, entry.name)
                if not compiled then
                    logger.warn("DiscoRead: update rejected:", syntax_err)
                    return notify(_("The update didn't pass its check, so nothing was changed."), 5)
                end
            end
            files[#files + 1] = { name = entry.name, body = body }
        end
    end
    local has_main = false
    for _i, f in ipairs(files) do if f.name == "main.lua" then has_main = true end end
    if not has_main then
        return notify(_("The update looked incomplete, so nothing was changed."), 5)
    end
    for _i, f in ipairs(files) do
        local out = io.open(dir .. "/" .. f.name .. ".new", "wb")
        if not out then
            return notify(_("Couldn't write to the plugin's folder, so nothing was changed."), 5)
        end
        out:write(f.body)
        out:close()
    end
    for _i, f in ipairs(files) do
        os.rename(dir .. "/" .. f.name .. ".new", dir .. "/" .. f.name)
    end
    UIManager:askForRestart(T(_("DiscoRead was updated to %1. Restart KOReader to use it."), tag:gsub("^v", "")))
end

-- ── Reader events ───────────────────────────────────────────────────────────

function DiscoRead:onReaderReady()
    self.quiet_until = 0
    UIManager:nextTick(function() self:sendProgress(true) end)
    UIManager:scheduleIn(15, function() self:checkForUpdate(false) end)
end

function DiscoRead:onPageUpdate() self:scheduleSend() end
function DiscoRead:onPosUpdate() self:scheduleSend() end

function DiscoRead:onResume()
    if self.ui.document then
        self.quiet_until = 0
        self:scheduleSend()
    end
end

function DiscoRead:onNetworkConnected()
    self.quiet_until = 0
    if self.ui.document then self:scheduleSend() end
end

-- Wi‑Fi usually drops as the device sleeps, so the helper also clears the
-- status by itself after ten quiet minutes.
function DiscoRead:onSuspend() self:clearPresence() end
function DiscoRead:onCloseDocument() self:clearPresence() end

function DiscoRead:onCloseWidget()
    UIManager:unschedule(self.flush)
end

return DiscoRead

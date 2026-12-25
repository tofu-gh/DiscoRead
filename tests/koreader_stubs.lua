-- Minimal stand-ins for the KOReader modules discoread.koplugin uses.
notes, saved, clock, tasks, next_input = {}, {}, 1000, {}, nil
inputs, next_choice, titles = {}, nil, {}  -- queued typing, the button to pick, dialog titles seen
os.time = function() return clock end

local JSON = { encode = function(t) return py_json_encode(t) end }
JSON.decode = function(s) return py_json_decode(s) end

local ltn12 = {
  source = { string = function(s) local done = false; return function() if done then return nil end done = true return s end end },
  sink = { table = function(t) return function(chunk) if chunk then t[#t + 1] = chunk end return 1 end end },
}

-- Binary data can't cross into Python as text, so it goes as hex.
function tohex(s) return (s:gsub(".", function(c) return string.format("%02x", c:byte()) end)) end
function fromhex(h) return (h:gsub("%x%x", function(x) return string.char(tonumber(x, 16)) end)) end

local http = { request = function(req)
  local body = req.source and req.source() or nil
  local status, text
  if body and req.headers["Content-Type"] == "application/octet-stream" then
    status, text = py_http_hex(req.url, req.method, req.headers, tohex(body))
  else
    status, text = py_http(req.url, req.method, req.headers, body)
  end
  if not status then return nil, text end
  if text and req.sink then req.sink(text) end
  return 1, status, {}, "HTTP"
end }

-- Stands in for LuaSec: "https://example.ts.net" reaches the local helper.
https_calls = 0
local https = { request = function(req)
  https_calls = https_calls + 1
  req.url = req.url:gsub("^https://example%.ts%.net", "http://127.0.0.1:17732")
  req.url = req.url:gsub("^https://api%.github%.com", "http://127.0.0.1:17740")
  req.url = req.url:gsub("^https://raw%.githubusercontent%.com", "http://127.0.0.1:17740")
  assert(req.verify == "peer" and req.cafile, "HTTPS must check certificates")
  return http.request(req)
end }

local socket = {
  gettime = python.eval("__import__('time').monotonic"),
  udp = function()
    local u = py_udp()
    return {
      setsockname = function() return 1 end, setoption = function() return 1 end, settimeout = function() return 1 end,
      sendto = function(self, data, ip, port) u.sendto(data, ip, port) return 1 end,
      receivefrom = function() return u.receivefrom() end,
      close = function() u.close() end,
    }
  end,
}

local Dialog = {}
function Dialog:new(o) o = o or {}; o.getInputText = function() return o.text_value end; o.onShowKeyboard = function() end; return o end
local Confirm = {}
function Confirm:new(o) o.is_confirm = true; return o end
restart_message = nil
local Choice = {}
function Choice:new(o) o = o or {}; o.is_choice = true; return o end
local UIManager = {
  show = function(_, w)
    if w.title then titles[#titles + 1] = w.title end
    if w.is_confirm then -- a ConfirmBox: accept it
      confirms = (confirms or 0) + 1
      return w.ok_callback()
    elseif w.is_choice then -- a ButtonDialog: press the button named next_choice
      for _, row in ipairs(w.buttons) do
        if row[1].text == next_choice then return row[1].callback() end
      end
      error("no button " .. tostring(next_choice) .. " in " .. tostring(w.title))
    elseif w.buttons and w.buttons[1] and w.buttons[1][2] then -- an InputDialog: type and press the main button
      if #inputs > 0 then w.text_value = table.remove(inputs, 1) else w.text_value = next_input end
      w.buttons[1][2].callback()
    elseif w.text then
      notes[#notes + 1] = w.text
    end
  end,
  close = function() end, forceRePaint = function() end,
  nextTick = function(_, f) f() end,
  askForRestart = function(_, msg) restart_message = msg end,
  scheduleIn = function(_, s, f) tasks[#tasks + 1] = { at = clock + s, f = f } end,
  unschedule = function(_, f) for i = #tasks, 1, -1 do if tasks[i].f == f then table.remove(tasks, i) end end end,
}
local function run_due()
  for i = #tasks, 1, -1 do local t = tasks[i]; if t.at <= clock then table.remove(tasks, i); t.f() end end
end

local stubs = {
  device = { model = "Kobo Libra 2" },
  ["ui/widget/infomessage"] = { new = function(_, o) return o end },
  ["ui/widget/inputdialog"] = Dialog,
  ["ui/widget/buttondialog"] = Choice,
  ["ui/widget/confirmbox"] = Confirm,
  ["ui/uimanager"] = UIManager,
  ["ui/widget/container/widgetcontainer"] = { extend = function(_, t) return t end },
  logger = { dbg = function() end, info = function() end, warn = function() end },
  gettext = function(s) return s end,
  ["ffi/util"] = { template = function(s, ...) local a = { ... }; return (s:gsub("%%(%d)", function(i) return tostring(a[tonumber(i)]) end)) end },
  ["ui/network/manager"] = { isOnline = function() return true end, runWhenOnline = function(_, f) f() end },
  socketutil = { set_timeout = function() end, reset_timeout = function() end },
  ["ffi/sha2"] = { sha256 = function(s) return py_sha256(s) end, hmac = function(_, key, msg) return py_hmac_hex(key, tohex(msg)) end },
  json = JSON, ltn12 = ltn12, ["socket.http"] = http, ["ssl.https"] = https, socket = socket,
}
local real_require = require
require = function(n) if stubs[n] ~= nil then return stubs[n] end return real_require(n) end
G_reader_settings = {
  readSetting = function(_, k, d) if saved[k] == nil then saved[k] = d end return saved[k] end,
  saveSetting = function(_, k, v) saved[k] = v end,
}

local Plugin = dofile(plugin_path)
local menu_items = {}
local pct = 0.0311
local ui = { menu = { registerToMainMenu = function(_, p) p:addToMainMenu(menu_items) end } }
local plugin = setmetatable({ ui = ui, cafile = ca_file }, { __index = Plugin })
plugin:init()

local function menu(text)
  for _, item in ipairs(menu_items.discoread.sub_item_table) do
    local t = item.text or item.text_func()
    if t == text then return item end
  end
end

function run_step(step)
  if step == "connect" then
    -- Search this Wi‑Fi, type the code, then skip the away-from-home question.
    next_choice = "Search this Wi‑Fi"
    inputs = { PAIR_CODE, "" }
    menu("Connect to computer…").callback({ updateItems = function() end })
  elseif step == "connect_ip" then
    -- Type the IP by hand, pair, and give an away-from-home address.
    next_choice = "Type its IP address"
    inputs = { "127.0.0.1:17732", PAIR_CODE, "https://example.ts.net" }
    plugin:connect()
  elseif step == "wrongcode" then
    next_choice = "Search this Wi‑Fi"
    inputs = { "0000" }
    plugin:connect()
  elseif step == "open" then
    ui.document = { file = "/mnt/onboard/Books/Xenos (2015).epub" }
    ui.doc_settings = { readSetting = function() return "56c4643fb04570b5d01de1e4a565c1a3" end }
    ui.doc_props = { title = "Xenos", authors = "Dan Abnett", identifiers = "urn:isbn:978-0-85787-069-8" }
    ui.rolling = { getLastPercent = function() return pct end }
    plugin:onReaderReady()
  elseif step == "turn" then
    pct = 0.0398
    plugin:onPageUpdate(); plugin:onPageUpdate(); plugin:onPosUpdate()
    local sends = 0
    for _, t in ipairs(tasks) do if t.f == plugin.flush then sends = sends + 1 end end
    assert(sends == 1, "page turns must coalesce into one send")
    clock = clock + 30; run_due()
  elseif step == "hide" then
    menu("Hide book title and author").callback()
  elseif step == "away" then
    -- Away from home: the home address is unreachable, the HTTPS one answers.
    next_input = "https://example.ts.net"
    menu("Away-from-home address…").callback({ updateItems = function() end })
    saved.discoread.server = "http://127.0.0.1:1"
    plugin.last_sent, plugin.last_percent, plugin.quiet_until = 0, nil, 0
    pct = 0.0412
    plugin:sendProgress(true)
  elseif step == "remote_first" then
    -- Once the away address worked, it is tried first next time.
    pct = 0.0431
    plugin:sendProgress(true)
  elseif step == "update_check" then
    plugin.path = update_dir
    plugin:checkForUpdate(true)
  elseif step == "update_auto_skipped" then
    -- The automatic check runs at most once a day.
    local before = confirms
    plugin:checkForUpdate(false)
    assert(confirms == before, "automatic check ran twice in a day")
  elseif step == "cover" then
    -- A book with its own cover, read with a helper that has a Funnel address.
    plugin.coverImage = function() return fromhex(COVER_HEX) end
    saved.discoread.hide_title = false
    ui.document = { file = "/mnt/us/documents/His Black Tongue.epub" }
    ui.doc_settings = { readSetting = function() return "a1b2c3d4e5f60718293a4b5c6d7e8f90" end }
    ui.doc_props = { title = "HIS BLACK TONGUE.", authors = "Mitchell Lüthi" }
    ui.rolling = { getLastPercent = function() return 0.25 end }
    plugin.last_sent, plugin.quiet_until = 0, 0
    plugin:onReaderReady()
  elseif step == "close" then
    plugin:onCloseDocument()
  end
end

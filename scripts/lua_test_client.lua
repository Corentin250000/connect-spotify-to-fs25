-- Minimal Lua HTTP client for the Go server.
-- Requires LuaSocket: luarocks install luasocket

local http = require("socket.http")
local ltn12 = require("ltn12")

local function request(method, url, body, headers)
	headers = headers or {}
	headers["User-Agent"] = headers["User-Agent"] or "lua-test-client/1.0"
	if body ~= nil then
		headers["Content-Length"] = tostring(#body)
	end

	local response = {}
	local ok, status, respHeaders, statusLine = http.request({
		method = method,
		url = url,
		headers = headers,
		source = body and ltn12.source.string(body) or nil,
		sink = ltn12.sink.table(response),
	})

	return ok, status, respHeaders, statusLine, table.concat(response)
end

local function print_response(ok, status, statusLine, body)
	print("ok: " .. tostring(ok))
	print("status: " .. tostring(status))
	print("statusLine: " .. tostring(statusLine))
	print("body: " .. tostring(body))
end

local baseUrl = os.getenv("SERVER_URL") or "http://127.0.0.1:8080"

-- Health check
local ok, status, _, statusLine, body = request("GET", baseUrl .. "/health")
print("/health")
print_response(ok, status, statusLine, body)

-- Spotify current user
ok, status, _, statusLine, body = request("GET", baseUrl .. "/spotify/me")
print("/spotify/me")
print_response(ok, status, statusLine, body)

-- Custom request example
-- Change method/path/body as needed.
local customBody = ""
local customHeaders = { ["Content-Type"] = "application/json" }

ok, status, _, statusLine, body = request("GET", baseUrl .. "/custom", customBody, customHeaders)
print("/custom")
print_response(ok, status, statusLine, body)

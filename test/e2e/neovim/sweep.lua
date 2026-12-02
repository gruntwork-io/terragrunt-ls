-- Runs an e2e plan through the terragrunt-ls Neovim plugin and writes one JSON record per file.
-- The plan and record formats are e2e.Plan and e2e.Record in internal/e2e.
--
-- Usage: nvim --headless --clean -l sweep.lua <terragrunt-ls> <plugin dir> <plan.json> <records.jsonl>

local server, plugin, plan_path, out_path = arg[1], arg[2], arg[3], arg[4]
assert(out_path, "usage: nvim --headless --clean -l sweep.lua <terragrunt-ls> <plugin dir> <plan.json> <records.jsonl>")

-- The server parses a file before it publishes diagnostics. Fixtures that call AWS
-- functions take up to 24 seconds.
local publish_timeout_ms = 60000
local request_timeout_ms = 10000

vim.opt.runtimepath:prepend(plugin)
-- Docs fetched from the docs site would make hovers depend on the network.
require("terragrunt-ls").setup({ cmd = { server, "--no-docs-fetch" } })

local plan = vim.json.decode(table.concat(vim.fn.readfile(plan_path), "\n"))
local out = assert(io.open(out_path, "w"))

-- Neovim stores diagnostics with byte columns, and records need the server's UTF-16 positions.
local published = {}
local publish = vim.lsp.handlers["textDocument/publishDiagnostics"]
vim.lsp.handlers["textDocument/publishDiagnostics"] = function(err, result, ctx)
	published[result.uri] = result.diagnostics
	return publish(err, result, ctx)
end

local function client_for(bufnr)
	return vim.lsp.get_clients({ bufnr = bufnr, name = "terragrunt-ls" })[1]
end

-- Sends method with params, which hold a position, and records why it failed in errors.
local function request(client, bufnr, method, params, errors)
	if client:is_stopped() then
		return nil
	end
	local at = string.format("%s at %d:%d", method, params.position.line, params.position.character)
	local response, err = client:request_sync(method, params, request_timeout_ms, bufnr)
	if client:is_stopped() then
		table.insert(errors, at .. ": terragrunt-ls exited")
		return nil
	end
	if response == nil then
		table.insert(errors, at .. ": " .. (err or "timeout"))
		return nil
	end
	if response.err then
		table.insert(errors, at .. ": " .. response.err.message)
		return nil
	end
	return response.result
end

local function hover_text(result)
	if result == nil or result == vim.NIL then
		return nil
	end
	local contents = result.contents
	if type(contents) == "string" then
		return contents
	end
	if contents.value ~= nil then
		return contents.value
	end
	local parts = {}
	for _, c in ipairs(contents) do
		table.insert(parts, type(c) == "string" and c or c.value)
	end
	return table.concat(parts, "\n")
end

local function locations(result)
	if result == nil or result == vim.NIL then
		return nil
	end
	if result.uri ~= nil or result.targetUri ~= nil then
		result = { result }
	end
	local out_locs = {}
	for _, l in ipairs(result) do
		table.insert(out_locs, { uri = l.uri or l.targetUri, range = l.range or l.targetSelectionRange })
	end
	return out_locs
end

local function rename_edits(result)
	if result == nil or result == vim.NIL then
		return nil
	end
	local edits = {}
	for uri, changes in pairs(result.changes or {}) do
		for _, e in ipairs(changes) do
			table.insert(edits, { uri = uri, range = e.range, newText = e.newText })
		end
	end
	for _, dc in ipairs(result.documentChanges or {}) do
		for _, e in ipairs(dc.edits or {}) do
			table.insert(edits, { uri = dc.textDocument.uri, range = e.range, newText = e.newText })
		end
	end
	return edits
end

local function completion_labels(result)
	if result == nil or result == vim.NIL then
		return nil
	end
	local items = result.items or result
	local labels = {}
	for _, item in ipairs(items) do
		table.insert(labels, item.label)
	end
	return labels
end

-- Returns the params for a request at probe, merged with extra. The probe counts UTF-16
-- code units, and the server may use another position encoding. Moving the cursor there
-- instead would not work at the end of a line, where Neovim keeps the cursor on the last
-- character.
local function params_at(client, bufnr, probe, extra)
	local line = vim.api.nvim_buf_get_lines(bufnr, probe.line, probe.line + 1, true)[1]
	local col = vim.str_byteindex(line, "utf-16", probe.character, false)
	return vim.tbl_extend("force", {
		textDocument = vim.lsp.util.make_text_document_params(bufnr),
		position = { line = probe.line, character = vim.str_utfindex(line, client.offset_encoding, col, false) },
	}, extra or {})
end

local function has(ops, op)
	return vim.tbl_contains(ops, op)
end

local function run_probe(client, bufnr, probe, errors)
	local r = { line = probe.line, character = probe.character }
	local function at(method, extra)
		return request(client, bufnr, method, params_at(client, bufnr, probe, extra), errors)
	end

	if has(probe.ops, "hover") then
		r.hover = hover_text(at("textDocument/hover"))
	end
	if has(probe.ops, "definition") then
		r.definition = locations(at("textDocument/definition"))
	end
	if has(probe.ops, "references") then
		r.references = locations(at("textDocument/references", { context = { includeDeclaration = true } }))
	end
	if has(probe.ops, "rename") then
		local prepared = at("textDocument/prepareRename")
		if prepared ~= nil and prepared ~= vim.NIL then
			r.prepareRename = prepared.range or prepared
			r.rename = rename_edits(at("textDocument/rename", { newName = "renamed" }))
		end
	end
	if has(probe.ops, "completion") then
		local context = { triggerKind = 1 }
		if probe.triggerCharacter then
			context = { triggerKind = 2, triggerCharacter = probe.triggerCharacter }
		end
		r.completion = completion_labels(at("textDocument/completion", { context = context }))
	end

	return r
end

-- Reports whether bufnr has no text at all. Neovim shows an empty file and a file of one
-- line ending alike, as one empty line with 'eol' set, but line2byte() tells them apart.
local function is_empty(bufnr)
	return vim.api.nvim_buf_call(bufnr, function()
		return vim.fn.line2byte(vim.fn.line("$") + 1) == -1
	end)
end

-- Returns the text of bufnr as a file: its lines joined by the line ending of its
-- 'fileformat', and a final one when 'eol' is set. A buffer left as one empty line is
-- empty when it was read from an empty file.
local function buffer_text(bufnr, was_empty)
	local lines = vim.api.nvim_buf_get_lines(bufnr, 0, -1, true)
	if was_empty and #lines == 1 and lines[1] == "" then
		return ""
	end
	local ending = ({ unix = "\n", dos = "\r\n", mac = "\r" })[vim.bo[bufnr].fileformat]
	local text = table.concat(lines, ending)
	if vim.bo[bufnr].eol then
		text = text .. ending
	end
	return text
end

-- Requests formatting and returns the buffer's text after applying the edits the way
-- vim.lsp.buf.format() does.
--
-- The edits go to a copy of the buffer that the server is not attached to. Editing the
-- buffer itself would send didChange, and the server would parse the file again while
-- the driver waits on the next one.
local function format(client, bufnr, errors)
	if client:is_stopped() then
		return nil
	end
	local params = vim.lsp.util.make_formatting_params({ tabSize = 2, insertSpaces = true })
	local response, err = client:request_sync("textDocument/formatting", params, request_timeout_ms, bufnr)
	if response == nil or response.err then
		table.insert(errors, "textDocument/formatting: " .. (err or (response and response.err.message) or "timeout"))
		return nil
	end

	local copy = vim.api.nvim_create_buf(false, true)
	vim.api.nvim_buf_set_lines(copy, 0, -1, true, vim.api.nvim_buf_get_lines(bufnr, 0, -1, true))
	for _, option in ipairs({ "eol", "fixeol", "fileformat" }) do
		vim.bo[copy][option] = vim.bo[bufnr][option]
	end
	vim.lsp.util.apply_text_edits(response.result or {}, copy, client.offset_encoding)

	-- Copying lines into the new buffer loses whether the file was empty.
	local text = buffer_text(copy, is_empty(bufnr))
	vim.api.nvim_buf_delete(copy, { force = true })
	return text
end

local function run_file(file)
	local path = plan.root .. "/" .. file.path
	local started = vim.uv.hrtime()
	vim.cmd.edit(vim.fn.fnameescape(path))
	local bufnr = vim.api.nvim_get_current_buf()
	local uri = vim.uri_from_bufnr(bufnr)
	local record = { path = file.path, attached = false, published = false, publishMillis = 0, errors = {} }

	if vim.wait(5000, function()
		local client = client_for(bufnr)
		return client ~= nil and client.initialized
	end, 5) then
		record.attached = true
		local client = client_for(bufnr)

		record.published = vim.wait(publish_timeout_ms, function()
			return published[uri] ~= nil
		end, 5)
		record.publishMillis = math.floor((vim.uv.hrtime() - started) / 1e6)
		record.diagnostics = published[uri] or {}

		record.probes = {}
		for _, probe in ipairs(file.probes) do
			table.insert(record.probes, run_probe(client, bufnr, probe, record.errors))
		end

		record.formatted = format(client, bufnr, record.errors)
	end

	out:write(vim.json.encode(record), "\n")
	out:flush()
	vim.cmd("bwipeout!")
end

for _, file in ipairs(plan.files) do
	run_file(file)
end

out:close()
for _, client in ipairs(vim.lsp.get_clients({ name = "terragrunt-ls" })) do
	client:stop()
end

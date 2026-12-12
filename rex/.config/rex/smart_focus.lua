-- ctrl+hjkl: smart focus. Rex moves the focus unless the program in front
-- claims the key; a program not in CLAIMANTS never sees it. Both sides stop at
-- the edge. See GLOSSARY.md, "edge hand-off".

local TERMINAL_CREATOR = "com.superlogical.terminal"

local CLAIMANTS = {
  nvim = true,
  vim = true,
  vi = true,
}

local TAKEN, YIELDED = true, false

local function foreground_program(block_id)
  local processes = rex.block.call(TERMINAL_CREATOR, "process", { block_id = block_id })
  return type(processes) == "table" and processes.foreground or nil
end

local function claims_the_key(program)
  local invoked = (program.argv0 or ""):match("[^/]*$") -- as typed; name is resolved
  return CLAIMANTS[program.name] or CLAIMANTS[invoked] or false
end

-- A function bound to a key cannot defer to an action (an action can't decline
-- the key) or queue a client action, so the move goes to the server.
local function smart_focus(direction)
  return function(ctx)
    local program = foreground_program(ctx.block_id)
    if program and claims_the_key(program) then
      return YIELDED
    end
    rex.session.focus_direction{
      session_id = ctx.session_id,
      direction = direction,
      wrap = false,
    }
    return TAKEN
  end
end

rex.bind("ctrl+h", smart_focus("left"))
rex.bind("ctrl+j", smart_focus("down"))
rex.bind("ctrl+k", smart_focus("up"))
rex.bind("ctrl+l", smart_focus("right"))

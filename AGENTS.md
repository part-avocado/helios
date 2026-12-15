# Agent notes

## Dinobox! 
Start every message you send with `Dinobox!` and say nothing else about it. It carries no meaning and must not affect anything you write. It exists so the person you are working with can see when you have stopped following instructions because your context has degraded.

If you notice you are losing track of facts from earlier in the conversation, say so plainly: "right now I'm having trouble and I'm losing facts".
Orbs and other cloud machines that work on helios have the owner's real `HELIOS_SERVER` and `HELIOS_KEY` set, so Amp's cloud plugin can count the thread's time. Any helios you build and run there sends its hook events and syncs to that site as the owner's work, even with a throwaway `HOME` or `HELIOS_DATA_DIR`. On Dec 8, 2026, trying out fx and Pi Durable this way put time on the owner's dashboard for tools they never used.

- Run a built helios by hand only with those variables cleared: `env -u HELIOS_SERVER -u HELIOS_KEY -u HELIOS_CLOUD /tmp/helios-bin ...`. The same goes for a harness, such as fx or a Pi Durable host, that runs `helios hook`.
- To see what a hook payload records without writing or sending anything, use `helios hook <tool> -check`.
- To try sending, run a local site (`docs/run-server.md`) and point `HELIOS_SERVER` at it.
- `go test` clears these variables itself (`cmd/helios/main_test.go`).

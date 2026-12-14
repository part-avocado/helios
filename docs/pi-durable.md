# Pi Durable

[Pi Durable](https://github.com/earendil-works/pi/tree/main/packages/durable) is an embedded library, so `helios setup` can't configure it. Install [`pi-durable/helios.ts`](https://github.com/part-avocado/helios/blob/main/pi-durable/helios.ts) in the host's registry:

```
import { Helios } from './helios.ts'

registry.install(Helios)
```

The extension runs `helios hook pi-durable` on:

| Event | Recorded as |
| --- | --- |
| First model request after your message | Your prompt, read on your computer, then discarded. |
| Reply with no tool calls | Turn end, with tokens in, out, and cached. |
| Built-in `edit` and `write` tools | Lines changed. |

- Sessions use the `pi.provider` session ID (kept across restarts); projects come from the working directory.
- helios must be on `PATH` or set in `HELIOS_PATH`.
- If helios isn't installed, the extension does nothing.
- Only new activity counts; past sessions aren't read.
- A hook replayed after a crash may record a prompt twice.

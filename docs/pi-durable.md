# Pi Durable

[Pi Durable](https://github.com/earendil-works/pi/tree/main/packages/durable) is a library that a program embeds, so `helios setup` can't add anything to it. The program that hosts it installs helios's extension, [`pi-durable/helios.ts`](https://github.com/part-avocado/helios/blob/main/pi-durable/helios.ts), in its registry:

```
import { Helios } from './helios.ts'

registry.install(Helios)
```

The extension runs `helios hook pi-durable` with:

| Event | Recorded as |
| --- | --- |
| A run's first model request, after your message | Your prompt, read on your computer, then discarded. |
| A reply that calls no tools | Turn end, with the turn's tokens in, out, and cached. |
| The built-in `edit` and `write` tools | Lines changed. |

- A session is a conversation, named by its `pi.provider` session ID, which stays the same across restarts. The project comes from the agent's working directory.
- helios must be on the host's `PATH`, or its path in `HELIOS_PATH`.
- If helios isn't installed, the extension does nothing and never blocks the agent.
- The host's storage isn't read, so time counts from when the extension is installed.
- A hook that Pi Durable runs again after a crash may record a prompt twice.

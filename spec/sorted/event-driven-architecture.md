---
implemented: true
summary: "Event-driven architecture with watch loop and runner pattern for file processing"
---
The application uses an event-driven architecture where filesystem events trigger the Runner. The main watch loop handles different event types (write, create, rename) with appropriate delays for debouncing. The Runner executes opencode commands using ACTION.md content as the instruction prompt.

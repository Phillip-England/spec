---
implemented: true
summary: "Concurrent execution handling with Runner struct to prevent overlapping opencode calls"
---
The Runner struct with mutex-based synchronization ensures that only one opencode execution runs at a time. It uses a pending flag system to queue additional runs when changes occur during active execution, preventing race conditions while ensuring all changes are eventually processed.

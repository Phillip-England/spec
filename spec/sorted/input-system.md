---
implemented: true
summary: "File-based input system using INPUT.md for user content submission"
---
Users provide input by writing content to ./spec/INPUT.md. The system monitors this file and when content is detected, it's automatically moved to the stage directory as a sequentially numbered file (0.md, 1.md, etc.). This provides a simple file-based interface for triggering actions.

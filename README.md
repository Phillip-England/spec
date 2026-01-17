# Spec

A Go-based CLI tool that creates a filesystem monitoring system for processing user input through staged files and triggering opencode actions.

## What It Does

Spec is a wrapper around opencode.ai that creates a simple file-based interface for:
- **File-based Workflow Management**: Write content to files to trigger AI-powered workflows
- **Automated File Processing**: Monitors filesystem changes and moves content through processing stages
- **AI Integration**: Executes sophisticated instructions for file management, organization, and implementation
- **Specification Management**: Maintains and organizes software specifications with implementation tracking

## Key Features

### Core Architecture
- **Filesystem Watching**: Real-time monitoring using `fsnotify` library
- **Event-Driven Processing**: Responds to file create/write/rename events with debouncing
- **Concurrent Safety**: Mutex-based synchronization prevents overlapping opencode calls
- **Sequential Processing**: Numbers staged files (0.md, 1.md, etc.) for ordered execution

### Directory Structure
```
spec/
├── INPUT.md           # User input file
├── ACTION.md          # Processing instructions
├── stage/             # Temporary staging area
└── sorted/            # Organized specification repository
```

### Processing Modes
- **Default**: Moves files from stage to sorted with proper organization
- **$prompt**: Executes commands exactly as written
- **$spellcheck**: Validates spelling across sorted files
- **$sort**: Reorganizes directory structure
- **$align**: Adds YAML frontmatter to files
- **$implement**: Implements unimplemented specifications
- **$backwash**: Updates specifications to match actual code

## Setup and Installation

### Prerequisites
- Go 1.25.3 or later
- `opencode` CLI tool (must be installed and available in PATH)
- Git (for version control)

### Installation
```bash
# Clone and build
git clone <repository-url>
cd spec
go build -o spec main.go

# Or install globally
go install
```

### Initialization
```bash
# Initialize the spec environment
./spec init

# Force reinitialization (overwrites existing)
./spec init --force
```

### Usage
```bash
# Start the watcher
./spec

# The tool monitors ./spec/INPUT.md and ./spec/stage/
# and automatically triggers opencode when changes are detected
```

## Dependencies

### Go Dependencies
- `github.com/fsnotify/fsnotify v1.9.0` - Filesystem monitoring
- `golang.org/x/sys v0.13.0` - System operations

### External Dependencies
- **opencode CLI** - Core AI execution engine

## Project Structure
```
spec/
├── main.go                 # Main application entry point
├── go.mod                  # Go module definition
├── go.sum                  # Dependency checksums
├── Makefile               # Build automation
├── spec/                  # Working directory (created by init)
│   ├── INPUT.md           # User input file
│   ├── ACTION.md          # Processing instructions
│   ├── stage/             # Staging area
│   └── sorted/            # Specification repository
└── README.md              # This documentation
```

## Use Cases

1. **Specification Management**: Create and organize software specifications with AI assistance
2. **Automated Documentation**: Generate and maintain technical documentation
3. **Code Implementation**: Use AI to implement features based on specifications
4. **File Organization**: Automatically organize and categorize files by content
5. **Workflow Automation**: Create custom workflows through file-based triggers

## Configuration

The system is configured through the `ACTION.md` file, which contains:
- Processing instructions for different file types
- Special commands with `$` prefixes
- Default behavior for regular files
- Organization and sorting rules

This tool bridges file-based workflows and AI-powered automation, making it particularly useful for managing complex software projects with extensive documentation and specification requirements.
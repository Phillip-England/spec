package main

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
)

const (
	specDir    = "./spec"
	stageDir   = "./spec/stage"
	sortedDir  = "./spec/sorted"
	inputFile  = "./spec/INPUT.md"
	actionFile = "./spec/ACTION.md"
)

func main() {
	// Handle CLI arguments for initialization
	if len(os.Args) > 1 && os.Args[1] == "init" {
		force := false
		if len(os.Args) > 2 && os.Args[2] == "--force" {
			force = true
		}
		if err := initSpec(force); err != nil {
			log.Fatalf("Error initializing spec: %v", err)
		}
		fmt.Println("Initialized ./spec environment.")
		return
	}

	// Start the watcher logic
	fmt.Println("Starting spec watcher...")
	if err := watch(); err != nil {
		log.Fatalf("Watcher error: %v", err)
	}
}

// initSpec creates the directory structure and default files
func initSpec(force bool) error {
	if force {
		if err := os.RemoveAll(specDir); err != nil {
			return fmt.Errorf("failed to remove existing spec dir: %w", err)
		}
	} else {
		if _, err := os.Stat(specDir); !os.IsNotExist(err) {
			return fmt.Errorf("./spec already exists. Use 'spec init --force' to overwrite")
		}
	}

	// Create directories
	dirs := []string{specDir, stageDir, sortedDir}
	for _, d := range dirs {
		if err := os.MkdirAll(d, 0755); err != nil {
			return err
		}
	}

	// Create INPUT.md if not exists
	if err := os.WriteFile(inputFile, []byte(""), 0644); err != nil {
		return err
	}

	// Create default ACTION.md content
	defaultAction :=
	The user has files on the ./spec/stage which need to be taken care of. Go through each file one by one, they may be different. If the file you find on the stage does not start with a
	The user has files on the ./spec/stage which need to be taken care of. Go through each file one by one, they may be different. If the file you find on the stage does not start with a `
	The user has files on the ./spec/stage which need to be taken care of. Go through each file one by one, they may be different. If the file you find on the stage does not start with a `$ flag, then carry out the DEFAULT BEHAVIOUR as listed below. However, if a file DOES have a flag, please use the chart below to determine which mode of action to carry out. For example, if you find a file on the stage which starts with $prompt then you will search the table below for the $prompt section and implement the logic in that block alone. If you find a flag at the top of a file, DO NOT EXECUTE THE DEFAULT BEHAVIOR. JUST DELETE THE FILE INSTEAD DO NOT SORT IT.

$prompt:
Take the contents of the file and do exactly what it says. Now, DO NOT EXECUTE THE DEFAULT BEHAVIOUR, JUST DELETE THE FILE DO NOT SORT IT.

$spellcheck:
Look at all the files in ./spec/sorted and please make sure they have proper spelling. Do not mess with things that seem to be spelled incorrectly on purpose for demonstration purpose and for the love of god please do not mess with any coding syntax or stuff like that. DO NOT EXECUTE THE DEFAULT BEHAVIOUR, JUST DELETE THE FILE DO NOT SORT IT.

$sort:
Please review all the files in ./spec/sorted and make sure the directories within are named appropriately for the content they represent. Go through all the files names and make sure they are good too. Reorganize and make sure this structure within best represents the content within. DO NOT EXECUTE THE DEFAULT BEHAVIOUR, JUST DELETE THE FILE DO NOT SORT IT.


$align:
Okay i need to go through all these files in ./spec/sorted and give them a top section like so:

```md
---
implemented: false
summary: "some summary of the file"
---
```

If a file already has an implementation and summary, leave it alone. However, you need to make sure the summary still lines up. If it doesn't change it. DO NOT EXECUTE THE DEFAULT BEHAVIOUR, JUST DELETE THE FILE DO NOT SORT IT.


DEFAULT BEHAVIOUR:
If you find one file in ./spec/stage without a $ flag, then you need also handle ALL of the other files without a flag in a single go. We should not make multiple rounds to mangage these. Do them all in one go. BUT, leave files WITH $ flags alone. They will be handled later. ONLY touch files without flags in this case.

Our goal is to move the files from ./spec/stage into ./spec/sorted. The files in ./spec/sorted are sorted based on their content. We want to make use of subdirectories and file names to clearly outline the structure of the ./spec/sorted dir at an eye's glance.

Please review the content of the files in ./spec/stage and ./spec/sorted then migrate the files from ./spec/stage into ./spec/sorted. Give the files descriptive names and place them with other artifacts which have similar or related content.

When you migrate the files over, we should have a top section for each file like so:

```md
---
implemented: false
summary: "this file talks about nice colors"
---
nice colors are cool
```

This enables us to keep track if certain components of the system have been implemented or not. This also gives us a way to see which files are new as all the new commands will implemented: false up front.

This gives all files in ./spec/sorted a summary and a tracker as to if it has been implemented or not.

If the new insertions create a need to restructure the entire ./spec/sorted directory, then please do so. Our goal is to ensure this directory has all the artifacts sorted by content. Before you completed execution, make sure the stage directory is empty, we may have added new files.

If the staging dir is empty we are done. If we find the staging directory is completely empty halt execution no need to do anything


$implement:
Go through the ./spec/sorted directory and see all the features which have not been implemented. Then, after learning what needs to be implmented, make sure you understand how the whole system works by reading the spec at ./spec/sorted and then also the code in this project that is implmenting the spec. After doing all that, please intergrate our new unimplemented specifications into our project. DO NOT EXECUTE THE DEFAULT BEHAVIOUR, JUST DELETE THE FILE DO NOT SORT IT.

$backwash:
Please read the code in this project to get an understanding of how it works and what it does. Then, after reviewing the code, see the spec implmeneted at ./spec/sorted and make sure the spec accurately reflects the software. If it does not, please overhaul the entire ./spec/sorted directory to make it accurately represent the project at hand. Then, mark all the files as implemented and make sure they have a good summary in a --- --- at the top YAML style. DO NOT EXECUTE THE DEFAULT BEHAVIOUR, JUST DELETE THE FILE DO NOT SORT IT.
`




	if err := os.WriteFile(actionFile, []byte(defaultAction), 0644); err != nil {
		return err
	}

	return nil
}

// Runner handles the sequential execution of opencode commands
type Runner struct {
	mu      sync.Mutex
	running bool
	pending bool
}

// Trigger signals that an execution is needed. If running, it queues a subsequent run.
func (r *Runner) Trigger() {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.running {
		// If already running, mark pending so it runs again immediately after finishing
		r.pending = true
		return
	}

	// Start the run loop in a goroutine
	r.running = true
	go r.runLoop()
}

func (r *Runner) runLoop() {
	for {
		r.execute()

		r.mu.Lock()
		if !r.pending {
			// Nothing else pending, stop running
			r.running = false
			r.mu.Unlock()
			return
		}
		// Reset pending and loop again
		r.pending = false
		r.mu.Unlock()
	}
}

func (r *Runner) execute() {
	// 1. Read the ACTION file content
	actionContent, err := os.ReadFile(actionFile)
	if err != nil {
		log.Printf("Error reading ACTION.md: %v", err)
		return
	}

	log.Println("Running opencode...")

	// 2. Run opencode with the content as an argument
	cmd := exec.Command("opencode", "run", string(actionContent))

	// Connect stdout/stderr to see output in console
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Run(); err != nil {
		log.Printf("Error running opencode: %v", err)
	} else {
		log.Println("opencode finished successfully.")
	}
}

func watch() error {
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return err
	}
	defer watcher.Close()

	runner := &Runner{}

	// Function to handle moving INPUT.md to stage
	handleInput := func() {
		// Read input
		content, err := os.ReadFile(inputFile)
		if err != nil {
			log.Printf("Error reading INPUT.md: %v", err)
			return
		}

		// If empty, ignore (this prevents loops when we truncate it)
		if len(strings.TrimSpace(string(content))) == 0 {
			return
		}

		// Determine next filename
		files, err := os.ReadDir(stageDir)
		if err != nil {
			log.Printf("Error reading stage dir: %v", err)
			return
		}

		maxID := -1
		for _, f := range files {
			if f.IsDir() || filepath.Ext(f.Name()) != ".md" {
				continue
			}
			name := strings.TrimSuffix(f.Name(), ".md")
			if id, err := strconv.Atoi(name); err == nil {
				if id > maxID {
					maxID = id
				}
			}
		}
		nextName := fmt.Sprintf("%d.md", maxID+1)
		destPath := filepath.Join(stageDir, nextName)

		// Move content to stage
		if err := os.WriteFile(destPath, content, 0644); err != nil {
			log.Printf("Error writing to stage: %v", err)
			return
		}
		log.Printf("Moved input to %s", destPath)

		// Clear input file
		if err := os.Truncate(inputFile, 0); err != nil {
			log.Printf("Error clearing INPUT.md: %v", err)
		}
	}

	// Add watchers
	if err := watcher.Add(inputFile); err != nil {
		// If INPUT.md doesn't exist yet, try initializing or warn
		log.Printf("Warning: Could not watch %s (run init first?): %v", inputFile, err)
	}
	if err := watcher.Add(stageDir); err != nil {
		log.Printf("Warning: Could not watch %s: %v", stageDir, err)
	}

	log.Printf("Watching %s and %s", inputFile, stageDir)

	// Event Loop
	for {
		select {
		case event, ok := <-watcher.Events:
			if !ok {
				return nil
			}

			// Handle INPUT.md changes
			if event.Name == inputFile || event.Name == filepath.Clean(inputFile) {
				if event.Op&fsnotify.Write == fsnotify.Write {
					// Add a small delay/debounce in case of partial writes
					time.Sleep(50 * time.Millisecond)
					handleInput()
				}
				// Re-add watcher if file was renamed/removed (common in some editors)
				if event.Op&fsnotify.Rename == fsnotify.Rename || event.Op&fsnotify.Remove == fsnotify.Remove {
					// Wait a moment for recreation
					time.Sleep(100 * time.Millisecond)
					_ = os.WriteFile(inputFile, []byte(""), 0644) // Ensure it exists
					_ = watcher.Add(inputFile)
				}
			}

			// Handle Stage Directory changes
			// We trigger run only on Create or Write events inside the stage directory
			if strings.HasPrefix(event.Name, filepath.Clean(stageDir)) {
				// Avoid triggering on the directory itself, only files inside
				if event.Name != filepath.Clean(stageDir) {
					if event.Op&fsnotify.Create == fsnotify.Create || event.Op&fsnotify.Write == fsnotify.Write {
						log.Printf("New content detected in stage (%s), triggering runner...", filepath.Base(event.Name))
						runner.Trigger()
					}
				}
			}

		case err, ok := <-watcher.Errors:
			if !ok {
				return nil
			}
			log.Println("Watcher error:", err)
		}
	}
}

// Helper to check if file is directory (not strictly used above but good for robustness)
func isDir(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}
	return info.IsDir()
}

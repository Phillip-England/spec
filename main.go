package main

import (
	"embed"
	"fmt"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
)

//go:embed templates/*
var templateFS embed.FS

var templates *template.Template

// Artifact represents a markdown file in the spec system
type Artifact struct {
	ID          string
	Filename    string
	Description string
	Content     string
	Path        string
	Filters     []string
	CreatedAt   time.Time
}

// Filter represents a filter markdown file
type Filter struct {
	Name    string
	Content string
	Path    string
}

// SortedCategory represents a category of artifacts
type SortedCategory struct {
	Name      string
	Artifacts []Artifact
}

// PendingQueue manages sequential processing of pending artifacts
type PendingQueue struct {
	mu         sync.Mutex
	queue      []string
	processing bool
}

var pendingQueue = &PendingQueue{}

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	command := os.Args[1]

	switch command {
	case "init":
		force := len(os.Args) > 2 && os.Args[2] == "--force"
		initSpec(force)
	case "serve":
		if len(os.Args) < 3 {
			fmt.Println("Usage: spec serve <port>")
			os.Exit(1)
		}
		port := os.Args[2]
		serve(port)
	default:
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Println("Usage:")
	fmt.Println("  spec init [--force]  Initialize a new .spec directory")
	fmt.Println("  spec serve <port>    Start the web server on the specified port")
}

func initSpec(force bool) {
	specDir := ".spec"

	if _, err := os.Stat(specDir); err == nil {
		if !force {
			fmt.Println("Error: .spec directory already exists. Use --force to overwrite.")
			os.Exit(1)
		}
		if err := os.RemoveAll(specDir); err != nil {
			log.Fatalf("Failed to remove existing .spec directory: %v", err)
		}
	}

	// Create .spec directory
	if err := os.MkdirAll(specDir, 0755); err != nil {
		log.Fatalf("Failed to create .spec directory: %v", err)
	}

	// Create new directory for new artifacts
	newDir := filepath.Join(specDir, "new")
	if err := os.MkdirAll(newDir, 0755); err != nil {
		log.Fatalf("Failed to create new directory: %v", err)
	}

	// Create pending directory for artifacts awaiting processing
	pendingDir := filepath.Join(specDir, "pending")
	if err := os.MkdirAll(pendingDir, 0755); err != nil {
		log.Fatalf("Failed to create pending directory: %v", err)
	}

	// Create artifact directory for processed artifacts
	artifactDir := filepath.Join(specDir, "artifact")
	if err := os.MkdirAll(artifactDir, 0755); err != nil {
		log.Fatalf("Failed to create artifact directory: %v", err)
	}

	// Create filters directory for filters
	filtersDir := filepath.Join(specDir, "filters")
	if err := os.MkdirAll(filtersDir, 0755); err != nil {
		log.Fatalf("Failed to create filters directory: %v", err)
	}

	// Create built-in filters
	if err := createBuiltInFilters(filtersDir); err != nil {
		log.Printf("Warning: Failed to create some built-in filters: %v", err)
	}

	fmt.Println("Initialized .spec directory successfully")
}

func serve(port string) {
	specDir := ".spec"
	if _, err := os.Stat(specDir); os.IsNotExist(err) {
		fmt.Println("Error: .spec directory does not exist. Run 'spec init' first.")
		os.Exit(1)
	}

	var err error
	templates, err = template.ParseFS(templateFS, "templates/*.html")
	if err != nil {
		log.Fatalf("Failed to parse templates: %v", err)
	}

	// Start the pending watcher in a goroutine
	go startPendingWatcher(specDir)

	// Routes
	http.HandleFunc("/", handleIndex)
	http.HandleFunc("/form/artifact", handleFormArtifact)
	http.HandleFunc("/form/push", handleFormPush)

	http.HandleFunc("/pending", handlePending)
	http.HandleFunc("/filter", handleFilter)
	http.HandleFunc("/filter/", handleFilterRoutes)
	http.HandleFunc("/artifact", handleArtifacts)
	http.HandleFunc("/artifact/view", handleArtifactViewPage)
	http.HandleFunc("/artifact/reprocess", handleArtifactReprocess)
	http.HandleFunc("/artifact/edit", handleArtifactEditPage)
	http.HandleFunc("/artifact/", handleArtifactRoutes)

	fmt.Printf("Server starting on http://localhost:%s\n", port)
	if err := http.ListenAndServe(":"+port, nil); err != nil {
		log.Fatalf("Server failed: %v", err)
	}
}

// startPendingWatcher watches the pending directory and processes artifacts sequentially
func startPendingWatcher(specDir string) {
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		log.Printf("Failed to create watcher: %v", err)
		return
	}
	defer watcher.Close()

	pendingDir := filepath.Join(specDir, "pending")

	// Process any existing files in pending directory on startup
	existingFiles, _ := os.ReadDir(pendingDir)
	for _, f := range existingFiles {
		if !f.IsDir() && strings.HasSuffix(f.Name(), ".md") {
			pendingQueue.enqueue(filepath.Join(pendingDir, f.Name()))
		}
	}
	go pendingQueue.processNext(specDir)

	err = watcher.Add(pendingDir)
	if err != nil {
		log.Printf("Failed to watch pending directory: %v", err)
		return
	}

	fmt.Println("Watching for pending artifacts in", pendingDir)

	for {
		select {
		case event, ok := <-watcher.Events:
			if !ok {
				return
			}
			if event.Op&fsnotify.Create == fsnotify.Create {
				if strings.HasSuffix(event.Name, ".md") {
					fmt.Printf("New pending artifact detected: %s\n", event.Name)
					// Small delay to ensure file is fully written
					time.Sleep(500 * time.Millisecond)
					pendingQueue.enqueue(event.Name)
					go pendingQueue.processNext(specDir)
				}
			}
		case err, ok := <-watcher.Errors:
			if !ok {
				return
			}
			log.Printf("Watcher error: %v", err)
		}
	}
}

// enqueue adds a file to the pending queue
func (pq *PendingQueue) enqueue(filePath string) {
	pq.mu.Lock()
	defer pq.mu.Unlock()
	// Check if already in queue
	for _, p := range pq.queue {
		if p == filePath {
			return
		}
	}
	pq.queue = append(pq.queue, filePath)
}

// processNext processes the next item in the queue
func (pq *PendingQueue) processNext(specDir string) {
	pq.mu.Lock()
	if pq.processing || len(pq.queue) == 0 {
		pq.mu.Unlock()
		return
	}
	pq.processing = true
	// Get oldest file (FIFO)
	filePath := pq.queue[0]
	pq.queue = pq.queue[1:]
	pq.mu.Unlock()

	// Process the artifact
	processPendingArtifact(filePath, specDir)

	pq.mu.Lock()
	pq.processing = false
	pq.mu.Unlock()

	// Check if there are more items to process
	go pq.processNext(specDir)
}

// processPendingArtifact applies filters and sorts the artifact
func processPendingArtifact(filePath string, specDir string) {
	fmt.Printf("Processing pending artifact: %s\n", filePath)

	// Read the file content
	content, err := os.ReadFile(filePath)
	if err != nil {
		log.Printf("Failed to read pending artifact %s: %v", filePath, err)
		return
	}

	contentStr := string(content)
	filters, artifactContent := parseFiltersFromContent(contentStr)

	// Get absolute path for the file
	absPath, err := filepath.Abs(filePath)
	if err != nil {
		absPath = filePath
	}

	// If no filters, just apply the sorting prompt
	if len(filters) == 0 {
		// Remove the --- --- section if present and rewrite the file
		if artifactContent != contentStr {
			if err := os.WriteFile(filePath, []byte(artifactContent), 0644); err != nil {
				log.Printf("Failed to update artifact %s: %v", filePath, err)
				return
			}
		}
	} else {
		// First, rewrite the file without the filter header
		if err := os.WriteFile(filePath, []byte(artifactContent), 0644); err != nil {
			log.Printf("Failed to update artifact %s: %v", filePath, err)
			return
		}

		// Apply each filter sequentially
		for _, filterPath := range filters {
			filterContent, err := os.ReadFile(filterPath)
			if err != nil {
				log.Printf("Failed to read filter %s: %v", filterPath, err)
				continue
			}

			prompt := fmt.Sprintf(
				"concerning the file found at %s and ONLY the file found at %s - %s",
				absPath, absPath, string(filterContent),
			)

			cmd := exec.Command("opencode", "run", prompt)
			cmd.Dir = specDir
			output, err := cmd.CombinedOutput()
			if err != nil {
				log.Printf("Failed to run opencode for filter %s on %s: %v\nOutput: %s", filterPath, filePath, err, string(output))
				continue
			}
			fmt.Printf("Applied filter %s to %s\n", filterPath, filePath)
		}
	}

	// Apply the sorting prompt
	sortingPrompt := fmt.Sprintf(`
You may only modify:
- the file at %s
- anything under the directory ./.spec/artifact

Task:
1) Read the content of %s.
2) DESCRIPTION HEADER (REQUIRED):
   - The artifact MUST begin with a description header in this format:
     ---
     A concise, human-readable summary of what this artifact describes.
     ---
   - If the description header is missing, ADD one.
   - If the description header exists but is unclear or inaccurate, REFINE it.
   - The description must accurately summarize the artifact content.
   - The description is used for browsing and must be suitable for display in a list view.
   - Keep the description concise (1-2 sentences max).
3) Review the ENTIRE directory structure under ./.spec/artifact (including all subfolders and filenames).
4) If the current artifact directory structure is not optimal, refactor it:
   - group related artifacts together by topic/content
   - create/rename/move directories as needed
   - rename files if needed to improve clarity
5) Move the pending artifact into the most appropriate directory under ./.spec/artifact.
6) Ensure the new artifact file name is descriptive snake_case (e.g. feature_overview.md), NOT a sequential numeric name.
7) Ensure the final artifact directory is clean, logical, and grouped by the meaning of the artifacts.
`, absPath, absPath)

	cmd := exec.Command("opencode", "run", sortingPrompt)
	cmd.Dir = specDir
	output, err := cmd.CombinedOutput()
	if err != nil {
		log.Printf("Failed to run sorting prompt for %s: %v\nOutput: %s", filePath, err, string(output))
		return
	}

	fmt.Printf("opencode sorted %s into artifact directory\n", filePath)
}

// parseFiltersFromContent extracts filters from the --- --- header
func parseFiltersFromContent(content string) ([]string, string) {
	content = strings.TrimSpace(content)
	if !strings.HasPrefix(content, "---") {
		return nil, content
	}

	// Find the closing ---
	lines := strings.Split(content, "\n")
	if len(lines) < 2 {
		return nil, content
	}

	var filters []string
	endIndex := -1

	for i := 1; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if line == "---" {
			endIndex = i
			break
		}
		if line != "" {
			filters = append(filters, line)
		}
	}

	if endIndex == -1 {
		return nil, content
	}

	// Get the content after the filter section
	remainingLines := lines[endIndex+1:]
	artifactContent := strings.TrimSpace(strings.Join(remainingLines, "\n"))

	return filters, artifactContent
}

// parseDescriptionFromContent extracts the description header from artifact content
// Description headers are --- blocks at the top of artifacts in .spec/artifact
func parseDescriptionFromContent(content string) (string, string) {
	content = strings.TrimSpace(content)
	if !strings.HasPrefix(content, "---") {
		return "", content
	}

	// Find the closing ---
	lines := strings.Split(content, "\n")
	if len(lines) < 2 {
		return "", content
	}

	var descriptionLines []string
	endIndex := -1

	for i := 1; i < len(lines); i++ {
		line := lines[i]
		if strings.TrimSpace(line) == "---" {
			endIndex = i
			break
		}
		descriptionLines = append(descriptionLines, line)
	}

	if endIndex == -1 {
		return "", content
	}

	// Get the description (joined lines, trimmed)
	description := strings.TrimSpace(strings.Join(descriptionLines, " "))

	// Get the content after the description section
	remainingLines := lines[endIndex+1:]
	artifactContent := strings.TrimSpace(strings.Join(remainingLines, "\n"))

	return description, artifactContent
}

// handleIndex shows the artifact submission form and list of new artifacts
func handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}

	// Load new artifacts to display below the textarea
	artifacts, err := loadNewArtifacts()
	if err != nil {
		log.Printf("Failed to load new artifacts: %v", err)
		artifacts = []Artifact{}
	}

	// Load filters for selection
	filters, err := loadFilters()
	if err != nil {
		log.Printf("Failed to load filters: %v", err)
		filters = []Filter{}
	}

	data := struct {
		Artifacts []Artifact
		Filters   []Filter
	}{
		Artifacts: artifacts,
		Filters:   filters,
	}

	if err := templates.ExecuteTemplate(w, "index.html", data); err != nil {
		http.Error(w, "Failed to render template", http.StatusInternalServerError)
	}
}

// handleFormArtifact receives new artifact submissions
func handleFormArtifact(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	if err := r.ParseForm(); err != nil {
		http.Error(w, "Failed to parse form", http.StatusBadRequest)
		return
	}

	content := r.FormValue("content")
	if content == "" {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}

	if err := saveNewArtifact(content); err != nil {
		http.Error(w, "Failed to save artifact", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// saveNewArtifact saves content to the new directory
func saveNewArtifact(content string) error {
	newDir := filepath.Join(".spec", "new")

	// Get the next sequential number
	nextNum := getNextArtifactNumber(newDir)

	// Create filename with sequential numbering
	filename := fmt.Sprintf("%06d.md", nextNum)
	filePath := filepath.Join(newDir, filename)

	return os.WriteFile(filePath, []byte(content), 0644)
}

// getNextArtifactNumber finds the next sequential number for artifacts
func getNextArtifactNumber(dir string) int {
	files, err := os.ReadDir(dir)
	if err != nil {
		return 1
	}

	maxNum := 0
	for _, f := range files {
		if f.IsDir() || !strings.HasSuffix(f.Name(), ".md") {
			continue
		}
		name := strings.TrimSuffix(f.Name(), ".md")
		var num int
		if _, err := fmt.Sscanf(name, "%d", &num); err == nil {
			if num > maxNum {
				maxNum = num
			}
		}
	}

	return maxNum + 1
}

// loadNewArtifacts loads all artifacts from the new directory
func loadNewArtifacts() ([]Artifact, error) {
	newDir := filepath.Join(".spec", "new")
	var artifacts []Artifact

	files, err := os.ReadDir(newDir)
	if err != nil {
		return nil, err
	}

	for _, f := range files {
		if f.IsDir() || !strings.HasSuffix(f.Name(), ".md") {
			continue
		}

		filePath := filepath.Join(newDir, f.Name())
		content, err := os.ReadFile(filePath)
		if err != nil {
			continue
		}

		info, err := f.Info()
		if err != nil {
			continue
		}

		artifacts = append(artifacts, Artifact{
			Filename:  f.Name(),
			Content:   string(content),
			Path:      filePath,
			CreatedAt: info.ModTime(),
		})
	}

	// Sort by filename (sequential order)
	sort.Slice(artifacts, func(i, j int) bool {
		return artifacts[i].Filename < artifacts[j].Filename
	})

	return artifacts, nil
}

// loadFilters loads all filters from the filter directory
func loadFilters() ([]Filter, error) {
	filterDir := filepath.Join(".spec", "filters")
	var filters []Filter

	files, err := os.ReadDir(filterDir)
	if err != nil {
		return nil, err
	}

	for _, f := range files {
		if f.IsDir() || !strings.HasSuffix(f.Name(), ".md") {
			continue
		}

		filePath := filepath.Join(filterDir, f.Name())
		content, err := os.ReadFile(filePath)
		if err != nil {
			continue
		}

		// Filter name is filename without .md extension
		name := strings.TrimSuffix(f.Name(), ".md")

		filters = append(filters, Filter{
			Name:    name,
			Content: string(content),
			Path:    filePath,
		})
	}

	// Sort alphabetically
	sort.Slice(filters, func(i, j int) bool {
		return filters[i].Name < filters[j].Name
	})

	return filters, nil
}

// handleFormPush moves an artifact from new to pending with filters
func handleFormPush(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	if err := r.ParseForm(); err != nil {
		http.Error(w, "Failed to parse form", http.StatusBadRequest)
		return
	}

	artifactFile := r.FormValue("artifact")
	if artifactFile == "" {
		http.Error(w, "No artifact specified", http.StatusBadRequest)
		return
	}

	// Get selected filters (checkboxes)
	selectedFilters := r.Form["filters"]

	// Read the artifact content
	artifactPath := filepath.Join(".spec", "new", artifactFile)
	content, err := os.ReadFile(artifactPath)
	if err != nil {
		http.Error(w, "Failed to read artifact", http.StatusInternalServerError)
		return
	}

	// Build the new content with filter header
	var newContent strings.Builder

	if len(selectedFilters) > 0 {
		newContent.WriteString("---\n")
		for _, filter := range selectedFilters {
			// Convert to absolute path
			absPath, err := filepath.Abs(filter)
			if err != nil {
				absPath = filter
			}
			newContent.WriteString(absPath + "\n")
		}
		newContent.WriteString("---\n\n")
	}
	newContent.Write(content)

	// Get the next pending number
	pendingDir := filepath.Join(".spec", "pending")
	nextNum := getNextArtifactNumber(pendingDir)
	pendingFilename := fmt.Sprintf("%06d.md", nextNum)
	pendingPath := filepath.Join(pendingDir, pendingFilename)

	// Write to pending directory
	if err := os.WriteFile(pendingPath, []byte(newContent.String()), 0644); err != nil {
		http.Error(w, "Failed to write to pending", http.StatusInternalServerError)
		return
	}

	// Remove from new directory
	if err := os.Remove(artifactPath); err != nil {
		log.Printf("Warning: failed to remove artifact from new directory: %v", err)
	}

	http.Redirect(w, r, "/pending", http.StatusSeeOther)
}

// handlePending shows the pending artifacts queue
func handlePending(w http.ResponseWriter, r *http.Request) {
	artifacts, err := loadPendingArtifacts()
	if err != nil {
		http.Error(w, "Failed to load pending artifacts", http.StatusInternalServerError)
		return
	}

	// Get currently processing file
	pendingQueue.mu.Lock()
	processing := pendingQueue.processing
	pendingQueue.mu.Unlock()

	data := struct {
		Artifacts  []Artifact
		Processing bool
	}{
		Artifacts:  artifacts,
		Processing: processing,
	}

	if err := templates.ExecuteTemplate(w, "pending.html", data); err != nil {
		http.Error(w, "Failed to render template", http.StatusInternalServerError)
	}
}

// loadPendingArtifacts loads artifacts from the pending directory
func loadPendingArtifacts() ([]Artifact, error) {
	pendingDir := filepath.Join(".spec", "pending")
	var artifacts []Artifact

	files, err := os.ReadDir(pendingDir)
	if err != nil {
		return nil, err
	}

	for _, f := range files {
		if f.IsDir() || !strings.HasSuffix(f.Name(), ".md") {
			continue
		}

		filePath := filepath.Join(pendingDir, f.Name())
		content, err := os.ReadFile(filePath)
		if err != nil {
			continue
		}

		info, err := f.Info()
		if err != nil {
			continue
		}

		// Parse filters from content
		filters, artifactContent := parseFiltersFromContent(string(content))

		artifacts = append(artifacts, Artifact{
			Filename:  f.Name(),
			Content:   artifactContent,
			Path:      filePath,
			Filters:   filters,
			CreatedAt: info.ModTime(),
		})
	}

	// Sort by filename (oldest first - FIFO)
	sort.Slice(artifacts, func(i, j int) bool {
		return artifacts[i].Filename < artifacts[j].Filename
	})

	return artifacts, nil
}

// handleFilter shows and manages filters
func handleFilter(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		if err := r.ParseForm(); err != nil {
			http.Error(w, "Failed to parse form", http.StatusBadRequest)
			return
		}

		name := r.FormValue("name")
		content := r.FormValue("content")

		if name == "" || content == "" {
			http.Error(w, "Name and content are required", http.StatusBadRequest)
			return
		}

		// Sanitize name (convert to snake_case)
		name = strings.ReplaceAll(strings.ToLower(name), " ", "_")
		if !strings.HasSuffix(name, ".md") {
			name += ".md"
		}

		// Ensure filters directory exists
		filtersDir := filepath.Join(".spec", "filters")
		if err := os.MkdirAll(filtersDir, 0755); err != nil {
			http.Error(w, "Failed to create filters directory", http.StatusInternalServerError)
			return
		}

		filterPath := filepath.Join(filtersDir, name)
		if err := os.WriteFile(filterPath, []byte(content), 0644); err != nil {
			http.Error(w, "Failed to save filter", http.StatusInternalServerError)
			return
		}

		http.Redirect(w, r, "/filter", http.StatusSeeOther)
		return
	}

	filters, err := loadFilters()
	if err != nil {
		log.Printf("Failed to load filters: %v", err)
		filters = []Filter{}
	}

	data := struct {
		Filters []Filter
	}{
		Filters: filters,
	}

	if err := templates.ExecuteTemplate(w, "filter.html", data); err != nil {
		http.Error(w, "Failed to render template", http.StatusInternalServerError)
	}
}

// handleFilterRoutes handles routes under /filter/
func handleFilterRoutes(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/filter/")
	parts := strings.Split(path, "/")

	if len(parts) == 0 || parts[0] == "" {
		http.NotFound(w, r)
		return
	}

	filterName := parts[0]
	if !strings.HasSuffix(filterName, ".md") {
		filterName += ".md"
	}

	action := ""
	if len(parts) > 1 {
		action = parts[1]
	}

	switch action {
	case "edit":
		handleFilterEdit(w, r, filterName)
	case "delete":
		handleFilterDelete(w, r, filterName)
	default:
		http.NotFound(w, r)
	}
}

// handleFilterEdit handles editing a filter
func handleFilterEdit(w http.ResponseWriter, r *http.Request, filterName string) {
	filterPath := filepath.Join(".spec", "filters", filterName)

	if r.Method == http.MethodPost {
		if err := r.ParseForm(); err != nil {
			http.Error(w, "Failed to parse form", http.StatusBadRequest)
			return
		}

		content := r.FormValue("content")
		if err := os.WriteFile(filterPath, []byte(content), 0644); err != nil {
			http.Error(w, "Failed to save filter", http.StatusInternalServerError)
			return
		}

		http.Redirect(w, r, "/filter", http.StatusSeeOther)
		return
	}

	content, err := os.ReadFile(filterPath)
	if os.IsNotExist(err) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, "Failed to read filter", http.StatusInternalServerError)
		return
	}

	data := struct {
		Filter Filter
	}{
		Filter: Filter{
			Name:    strings.TrimSuffix(filterName, ".md"),
			Content: string(content),
			Path:    filterPath,
		},
	}

	if err := templates.ExecuteTemplate(w, "filter_edit.html", data); err != nil {
		http.Error(w, "Failed to render template", http.StatusInternalServerError)
	}
}

// handleFilterDelete handles deleting a filter
func handleFilterDelete(w http.ResponseWriter, r *http.Request, filterName string) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	filterPath := filepath.Join(".spec", "filters", filterName)
	if err := os.Remove(filterPath); err != nil {
		http.Error(w, "Failed to delete filter", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, "/filter", http.StatusSeeOther)
}

// handleArtifacts shows all processed artifacts
func handleArtifacts(w http.ResponseWriter, r *http.Request) {
	categories, err := loadArtifacts()
	if err != nil {
		http.Error(w, "Failed to load artifacts", http.StatusInternalServerError)
		return
	}

	data := struct {
		Categories []SortedCategory
	}{
		Categories: categories,
	}

	if err := templates.ExecuteTemplate(w, "artifacts.html", data); err != nil {
		http.Error(w, "Failed to render template", http.StatusInternalServerError)
	}
}

// loadArtifacts loads all artifacts from the artifact directory
func loadArtifacts() ([]SortedCategory, error) {
	artifactDir := filepath.Join(".spec", "artifact")
	categoryMap := make(map[string][]Artifact)

	err := filepath.WalkDir(artifactDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if d.IsDir() || !strings.HasSuffix(d.Name(), ".md") {
			return nil
		}

		content, err := os.ReadFile(path)
		if err != nil {
			return nil
		}

		info, err := d.Info()
		if err != nil {
			return nil
		}

		// Get category from path (subdirectory name)
		relPath, _ := filepath.Rel(artifactDir, path)
		category := filepath.Dir(relPath)
		if category == "." {
			category = "Uncategorized"
		}

		// Parse description header from artifact content
		contentStr := string(content)
		description, bodyContent := parseDescriptionFromContent(contentStr)

		categoryMap[category] = append(categoryMap[category], Artifact{
			Filename:    d.Name(),
			Description: description,
			Content:     bodyContent,
			Path:        path,
			CreatedAt:   info.ModTime(),
		})

		return nil
	})

	if err != nil {
		return nil, err
	}

	// Convert map to sorted slice
	var categories []SortedCategory
	for name, artifacts := range categoryMap {
		// Sort artifacts within category by creation time
		sort.Slice(artifacts, func(i, j int) bool {
			return artifacts[i].CreatedAt.After(artifacts[j].CreatedAt)
		})
		categories = append(categories, SortedCategory{
			Name:      name,
			Artifacts: artifacts,
		})
	}

	// Sort categories alphabetically
	sort.Slice(categories, func(i, j int) bool {
		return categories[i].Name < categories[j].Name
	})

	return categories, nil
}

// handleArtifactRoutes handles routes under /artifact/
func handleArtifactRoutes(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/artifact/")

	// Check if this is an action (edit/delete)
	if strings.HasSuffix(path, "/edit") || strings.HasSuffix(path, "/delete") {
		parts := strings.Split(path, "/")
		action := parts[len(parts)-1]
		artPath := strings.Join(parts[:len(parts)-1], "/")

		switch action {
		case "edit":
			handleArtifactEdit(w, r, artPath)
		case "delete":
			handleArtifactDelete(w, r, artPath)
		}
		return
	}

	handleArtifactView(w, r, path)
}

// handleArtifactView shows a single artifact
func handleArtifactView(w http.ResponseWriter, r *http.Request, artPath string) {
	if !strings.HasSuffix(artPath, ".md") {
		artPath += ".md"
	}

	filePath := filepath.Join(".spec", "artifact", artPath)
	content, err := os.ReadFile(filePath)
	if os.IsNotExist(err) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, "Failed to read artifact", http.StatusInternalServerError)
		return
	}

	info, err := os.Stat(filePath)
	if err != nil {
		http.Error(w, "Failed to get file info", http.StatusInternalServerError)
		return
	}

	data := struct {
		Artifact Artifact
		URLPath  string
	}{
		Artifact: Artifact{
			Filename:  filepath.Base(artPath),
			Content:   string(content),
			Path:      filePath,
			CreatedAt: info.ModTime(),
		},
		URLPath: strings.TrimSuffix(artPath, ".md"),
	}

	if err := templates.ExecuteTemplate(w, "artifact.html", data); err != nil {
		http.Error(w, "Failed to render template", http.StatusInternalServerError)
	}
}

// handleArtifactEdit handles editing an artifact
func handleArtifactEdit(w http.ResponseWriter, r *http.Request, artPath string) {
	if !strings.HasSuffix(artPath, ".md") {
		artPath += ".md"
	}

	filePath := filepath.Join(".spec", "artifact", artPath)

	if r.Method == http.MethodPost {
		if err := r.ParseForm(); err != nil {
			http.Error(w, "Failed to parse form", http.StatusBadRequest)
			return
		}

		content := r.FormValue("content")
		if err := os.WriteFile(filePath, []byte(content), 0644); err != nil {
			http.Error(w, "Failed to save artifact", http.StatusInternalServerError)
			return
		}

		http.Redirect(w, r, "/artifact/"+strings.TrimSuffix(artPath, ".md"), http.StatusSeeOther)
		return
	}

	content, err := os.ReadFile(filePath)
	if os.IsNotExist(err) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, "Failed to read artifact", http.StatusInternalServerError)
		return
	}

	info, err := os.Stat(filePath)
	if err != nil {
		http.Error(w, "Failed to get file info", http.StatusInternalServerError)
		return
	}

	data := struct {
		Artifact Artifact
		URLPath  string
	}{
		Artifact: Artifact{
			Filename:  filepath.Base(artPath),
			Content:   string(content),
			Path:      filePath,
			CreatedAt: info.ModTime(),
		},
		URLPath: strings.TrimSuffix(artPath, ".md"),
	}

	if err := templates.ExecuteTemplate(w, "artifact_edit.html", data); err != nil {
		http.Error(w, "Failed to render template", http.StatusInternalServerError)
	}
}

// handleArtifactDelete handles deleting an artifact
func handleArtifactDelete(w http.ResponseWriter, r *http.Request, artPath string) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	if !strings.HasSuffix(artPath, ".md") {
		artPath += ".md"
	}

	filePath := filepath.Join(".spec", "artifact", artPath)

	if err := os.Remove(filePath); err != nil {
		if os.IsNotExist(err) {
			http.NotFound(w, r)
			return
		}
		http.Error(w, "Failed to delete artifact", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, "/artifact", http.StatusSeeOther)
}

// handleArtifactViewPage handles GET /artifact/view - displays a single artifact
func handleArtifactViewPage(w http.ResponseWriter, r *http.Request) {
	// Get artifact path from query parameter
	artPath := r.URL.Query().Get("path")
	if artPath == "" {
		http.Error(w, "No artifact path specified", http.StatusBadRequest)
		return
	}

	// Read the artifact content
	content, err := os.ReadFile(artPath)
	if os.IsNotExist(err) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, "Failed to read artifact", http.StatusInternalServerError)
		return
	}

	info, err := os.Stat(artPath)
	if err != nil {
		http.Error(w, "Failed to get file info", http.StatusInternalServerError)
		return
	}

	// Load filters for selection
	filters, err := loadFilters()
	if err != nil {
		log.Printf("Failed to load filters: %v", err)
		filters = []Filter{}
	}

	// Get absolute path for the artifact
	absPath, err := filepath.Abs(artPath)
	if err != nil {
		absPath = artPath
	}

	data := struct {
		Artifact Artifact
		Filters  []Filter
		AbsPath  string
	}{
		Artifact: Artifact{
			Filename:  filepath.Base(artPath),
			Content:   string(content),
			Path:      artPath,
			CreatedAt: info.ModTime(),
		},
		Filters: filters,
		AbsPath: absPath,
	}

	if err := templates.ExecuteTemplate(w, "artifact_view.html", data); err != nil {
		http.Error(w, "Failed to render template", http.StatusInternalServerError)
	}
}

// handleArtifactReprocess handles POST /artifact/reprocess - re-queue artifact for processing
func handleArtifactReprocess(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	if err := r.ParseForm(); err != nil {
		http.Error(w, "Failed to parse form", http.StatusBadRequest)
		return
	}

	artifactPath := r.FormValue("artifact")
	if artifactPath == "" {
		http.Error(w, "No artifact specified", http.StatusBadRequest)
		return
	}

	// Get selected filters
	selectedFilters := r.Form["filters"]

	// Read the artifact content
	content, err := os.ReadFile(artifactPath)
	if err != nil {
		http.Error(w, "Failed to read artifact", http.StatusInternalServerError)
		return
	}

	// Build the new content with filter header
	var newContent strings.Builder

	if len(selectedFilters) > 0 {
		newContent.WriteString("---\n")
		for _, filter := range selectedFilters {
			// Convert to absolute path
			absPath, err := filepath.Abs(filter)
			if err != nil {
				absPath = filter
			}
			newContent.WriteString(absPath + "\n")
		}
		newContent.WriteString("---\n\n")
	}
	newContent.Write(content)

	// Get the next pending number
	pendingDir := filepath.Join(".spec", "pending")
	nextNum := getNextArtifactNumber(pendingDir)
	pendingFilename := fmt.Sprintf("%06d.md", nextNum)
	pendingPath := filepath.Join(pendingDir, pendingFilename)

	// Write to pending directory
	if err := os.WriteFile(pendingPath, []byte(newContent.String()), 0644); err != nil {
		http.Error(w, "Failed to write to pending", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, "/pending", http.StatusSeeOther)
}

// handleArtifactEditPage handles POST /artifact/edit - save edited artifact content
func handleArtifactEditPage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	if err := r.ParseForm(); err != nil {
		http.Error(w, "Failed to parse form", http.StatusBadRequest)
		return
	}

	artifactPath := r.FormValue("path")
	if artifactPath == "" {
		http.Error(w, "No artifact path specified", http.StatusBadRequest)
		return
	}

	content := r.FormValue("content")
	if err := os.WriteFile(artifactPath, []byte(content), 0644); err != nil {
		http.Error(w, "Failed to save artifact", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, "/artifact/view?path="+artifactPath, http.StatusSeeOther)
}

var builtInFilters = map[string]string{
	"normalize_markdown.md": `# Normalize Markdown Formatting

Ensure consistent Markdown formatting throughout the artifact.

## Rules

1. Heading levels should be sequential (don't skip from h1 to h3)
2. Add blank lines around headings and code blocks
3. Fix inconsistent list indentation (use 2 spaces per level)
4. Ensure code blocks have appropriate language hints
5. Normalize line endings to LF

## Transformation

Transform the content to follow standard Markdown conventions while preserving all semantic meaning.`,

	"ensure_description_header.md": `# Ensure Description Header

Guarantee that a valid description block exists at the top of the artifact.

## Rules

1. If no description block exists, create one based on the content summary
2. If description is vague or overly long, refine it to be concise
3. Description should be 1-2 sentences maximum
4. Description must accurately summarize the artifact's purpose

## Format

The description must be enclosed in triple dashes:
---
Concise summary of the artifact content.
---

## Transformation

Read the full artifact content and either create or refine the description header.`,

	"remove_redundant_content.md": `# Remove Redundant Content

Detect and remove duplicated paragraphs or repeated explanations within a single artifact.

## Rules

1. Identify paragraphs that are duplicated verbatim
2. Find near-duplicates that repeat the same information
3. Remove redundancy while preserving all unique information
4. Keep the clearest, most complete version of any repeated content

## Transformation

Consolidate duplicate information into a single, clear statement.`,

	"clarify_ambiguous_language.md": `# Clarify Ambiguous Language

Rewrite vague or ambiguous statements to be more precise.

## Rules

1. Replace pronouns ("it", "this", "that") with explicit references
2. Clarify undefined terms by naming them explicitly
3. Replace vague quantifiers ("some", "many", "a few") with specific numbers or ranges
4. Make implicit assumptions explicit
5. Convert passive voice to active voice where appropriate

## Transformation

Identify ambiguous language and replace with clear, specific statements.`,

	"extract_decisions.md": `# Extract Decisions

Identify concrete decisions embedded in prose and rewrite them into clear declarative statements.

## Rules

1. Find statements that indicate choices made (e.g., "we decided to...", "we chose to...")
2. Rewrite as imperative or declarative requirements (e.g., "The system must...", "The UI shall...")
3. Preserve the reasoning context but separate the actual decision
4. Mark each decision clearly

## Transformation

Extract and formalize all decisions found in the content.`,

	"separate_requirements_and_notes.md": `# Separate Requirements and Notes

Split mixed content into clearer sections for requirements, constraints, and notes.

## Rules

1. Identify requirements (what the system must do)
2. Identify constraints (limitations and restrictions)
3. Identify notes and commentary (additional context)
4. Organize into distinct sections

## Transformation

Restructure the content into clearly labeled sections.`,

	"flag_open_questions.md": `# Flag Open Questions

Detect unresolved questions and mark them explicitly.

## Rules

1. Identify questions embedded in the content
2. Distinguish between resolved and unresolved questions
3. Mark unresolved questions for attention
4. Preserve all questions in context

## Format

Use a consistent marker for open questions:
[OPEN QUESTION: <question text>]

## Transformation

Identify and flag all open questions without resolving them.`,

	"align_with_existing_spec.md": `# Align With Existing Spec

Cross-reference existing artifacts to ensure consistency.

## Rules

1. Review existing artifacts in the specification
2. Flag any contradictions with existing content
3. Suggest alignment with existing terminology
4. Maintain consistent concept usage

## Transformation

Identify conflicts and suggest resolutions that align with the existing specification.`,

	"suggest_better_filenames.md": `# Suggest Better Filenames

Propose a descriptive snake_case filename based on the artifact's content.

## Rules

1. Analyze the artifact content to identify its main topic
2. Generate a concise, descriptive filename in snake_case
3. The filename should be meaningful without needing to read the content
4. Avoid generic names like "artifact" or "note"

## Transformation

Provide a single-line filename suggestion at the end of the filter output.`,

	"summarize_for_browser.md": `# Summarize for Browser

Refine the description header specifically for browsing optimization.

## Rules

1. Optimize the description for quick scanning
2. Avoid implementation details in the description
3. Focus on intent and scope
4. Keep it under 100 characters if possible
5. Make it descriptive enough to distinguish from other artifacts

## Transformation

Rewrite the description header to be browser-optimized while maintaining accuracy.`,
}

func createBuiltInFilters(filtersDir string) error {
	for filename, content := range builtInFilters {
		filterPath := filepath.Join(filtersDir, filename)
		if _, err := os.Stat(filterPath); os.IsNotExist(err) {
			if err := os.WriteFile(filterPath, []byte(content), 0644); err != nil {
				return err
			}
		}
	}
	return nil
}

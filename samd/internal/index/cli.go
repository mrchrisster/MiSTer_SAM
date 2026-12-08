package index

import (
	"flag"
	"fmt"
	"io"
	"strings"
	"time"
)

// Exit codes: games found, a clean scan with nothing found, or a failure.
const (
	ExitGames   = 0
	ExitNoGames = 8
	ExitFailed  = 2
)

// Main runs the samindex command line that SAM's scripts call:
//
//	samindex -q -s nes -o DIR      write DIR/nes_gamelist.txt
//	samindex -q -s amiga -d        print "amiga:/media/fat/games/Amiga"
//	samindex -p -s all -o DIR      progress lines for a dialog gauge
func Main(args []string, stdout, stderr io.Writer, sc Scanner, version string) int {
	fs := flag.NewFlagSet("samindex", flag.ContinueOnError)
	fs.SetOutput(stderr)
	out := fs.String("o", ".", "gamelist files directory")
	filter := fs.String("s", "all", "list of systems to index (comma separated)")
	progress := fs.Bool("p", false, "print output for dialog gauge")
	quiet := fs.Bool("q", false, "suppress all status output")
	detect := fs.Bool("d", false, "list active system folders")
	noDupes := fs.Bool("nodupes", false, "filter out duplicate games")
	showVersion := fs.Bool("version", false, "print the version and exit")
	if err := fs.Parse(args); err != nil {
		return ExitFailed
	}
	if *showVersion {
		fmt.Fprintln(stdout, "samindex", version)
		return ExitGames
	}

	var systems []System
	if *filter == "all" {
		systems = All()
	} else {
		for _, id := range strings.Split(*filter, ",") {
			if id = strings.TrimSpace(id); id == "" {
				continue
			}
			s, err := Lookup(id)
			if err != nil {
				fmt.Fprintf(stderr, "samindex: %v\n", err)
				continue
			}
			systems = append(systems, s)
		}
	}

	if *detect {
		for _, s := range systems {
			for _, f := range sc.Folders(s, true) {
				fmt.Fprintf(stdout, "%s:%s\n", s.SamID, f)
			}
		}
		return ExitGames
	}

	start := time.Now()
	type job struct {
		sys    System
		folder string
	}
	var jobs []job
	for _, s := range systems {
		for _, f := range sc.Folders(s, false) {
			jobs = append(jobs, job{s, f})
		}
	}
	say := func(step int, text string) {
		if *quiet {
			return
		}
		if *progress {
			pct := 100
			if len(jobs) > 0 {
				pct = step * 100 / len(jobs)
			}
			fmt.Fprintf(stdout, "XXX\n%d\n%s\nXXX\n", pct, text)
		} else {
			fmt.Fprintln(stdout, text)
		}
	}

	total, failed, step := 0, false, 0
	for _, s := range systems {
		var files []string
		for _, j := range jobs {
			if j.sys.SamID != s.SamID {
				continue
			}
			say(step, fmt.Sprintf("Scanning %s (%s)", s.SamID, j.folder))
			step++
			f, err := sc.Files(s, j.folder)
			if err != nil {
				fmt.Fprintf(stderr, "samindex: %v\n", err)
				failed = true
				continue
			}
			files = append(files, f...)
		}
		if *noDupes {
			files = UniqueNames(files)
		}
		// Like main's samindex, an empty result leaves any old list alone.
		if len(files) == 0 {
			continue
		}
		if err := WriteList(*out, s.ListName(), files); err != nil {
			fmt.Fprintf(stderr, "samindex: %v\n", err)
			failed = true
			continue
		}
		total += len(files)
	}
	say(len(jobs), fmt.Sprintf("Indexing complete (%d games in %ds)", total, int(time.Since(start).Seconds())))
	// As in main's samindex, games from the folders that could be read
	// count as success even if another folder failed.
	switch {
	case total > 0:
		return ExitGames
	case failed:
		return ExitFailed
	}
	return ExitNoGames
}

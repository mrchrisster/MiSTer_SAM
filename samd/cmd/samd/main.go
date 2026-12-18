// Command samd is the Go core of MiSTer Super Attract Mode.
//
//	samd daemon [-v]             watcher, attract sessions and the command socket
//	samd start|stop|next|prev|play|ignore|pause|reload|status [core]   talk to the daemon
//	samd watch [-dry-run] [-v]   the watcher alone (replaces MiSTer_SAM_MCP)
//	samd devices                  input devices, tab separated: id, skip, kinds, name (the menu's list)
//	samd joy id /dev/input/jsN    print the pad's vendor_product id
//	samd joy button /dev/input/jsN wait for a button press and print its number
//	samd index [samindex flags]   build game lists (also runs as "samindex")
//	samd version
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/mrchrisster/MiSTer_SAM/samd/internal/control"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/daemon"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/index"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/ini"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/input"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/search"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/watch"
	"github.com/mrchrisster/MiSTer_SAM/samd/internal/zaparoo"
)

var version = "dev"

const (
	scripts  = "/media/fat/Scripts"
	samDir   = scripts + "/.MiSTer_SAM"
	iniPath  = scripts + "/MiSTer_SAM.ini"
	onScript = scripts + "/MiSTer_SAM_on.sh"
	tmpDir   = "/tmp/.SAM_tmp"
)

func main() {
	// Called as samindex (bash: exec -a samindex samd), behave exactly like
	// the samindex binary SAM's scripts already call.
	if filepath.Base(os.Args[0]) == "samindex" {
		os.Exit(index.Main(os.Args[1:], os.Stdout, os.Stderr, index.Scanner{}, version))
	}
	if len(os.Args) < 2 {
		usage()
	}
	var err error
	switch os.Args[1] {
	case "daemon":
		err = cmdDaemon(os.Args[2:])
	case "start", "stop", "next", "skip", "prev", "previous", "back", "play", "playcurrent", "ignore", "pause", "favorite", "status", "ping", "reload":
		os.Exit(cmdClient(os.Args[1], os.Args[2:]))
	case "find":
		os.Exit(cmdFind(strings.Join(os.Args[2:], " ")))
	case "launch":
		if len(os.Args) != 4 {
			usage()
		}
		rep, err := control.Call(daemon.Socket, control.Request{Cmd: "launch", Core: strings.ToLower(os.Args[2]), Path: os.Args[3]}, 2*time.Second)
		if err == nil && !rep.OK {
			err = errors.New(rep.Error)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "samd:", err)
			os.Exit(1)
		}
	case "legacy-mode":
		// The mode= value an ini from before mode= means (bash migration).
		v, err := ini.Load(iniPath)
		if err != nil {
			fmt.Fprintln(os.Stderr, "samd:", err)
			os.Exit(1)
		}
		fmt.Println(daemon.ModeFromLegacy(v))
	case "diag":
		err = cmdDiag(os.Args[2:])
	case "controller", "c":
		err = cmdController()
	case "watch":
		err = cmdWatch(os.Args[2:])
	case "joy":
		err = cmdJoy(os.Args[2:])
	case "devices":
		err = cmdDevices()
	case "index":
		os.Exit(index.Main(os.Args[2:], os.Stdout, os.Stderr, index.Scanner{}, version))
	case "version":
		fmt.Println(version)
	default:
		usage()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "samd:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: samd daemon [-v] | start|stop|next|prev|play|ignore|pause|reload|status [core] | find WORDS | launch CORE PATH | controller | watch [-dry-run] [-v] | index [samindex flags] | devices | joy id|button /dev/input/jsN [seconds] | joy keys [set start=Enter,P next=N prev=B ignore=I mute=M favorite=F | reset] | joy all [labels | set start=Start next=Select [prev=L] [ignore=R] [mute=Y] [favorite=X] | reset] | joy pads | joy labels /dev/input/jsN | joy get ID | joy set ID NAME start=N next=N [prev=N] [ignore=N] [mute=N] [favorite=N] | joy unset ID | version")
	os.Exit(2)
}

// signalContext ends on SIGTERM, SIGINT or SIGHUP (tmux kill-session).
func signalContext() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)
}

// cmdDevices lists the connected input devices for the menu's ignore
// list: "ID<TAB>SKIP<TAB>KINDS<TAB>NAME", SKIP "listed", "light gun" or "-".
func cmdDevices() error {
	v, err := ini.Load(iniPath)
	if err != nil {
		return err
	}
	devs, err := input.Paths{}.LoadDevices()
	if err != nil {
		return err
	}
	for _, l := range input.List(devs, input.ParseIgnore(v["ignore_input_devices"])) {
		skip, kinds := l.Skip, strings.Join(l.Kinds, ",")
		if skip == "" {
			skip = "-"
		}
		if kinds == "" {
			kinds = "-"
		}
		name := strings.Map(func(r rune) rune {
			if r == '\t' || r == '\n' || r == '"' {
				return ' '
			}
			return r
		}, l.Name)
		fmt.Printf("%s\t%s\t%s\t%s\n", l.ID, skip, kinds, name)
	}
	return nil
}

func cmdWatch(args []string) error {
	fs := flag.NewFlagSet("watch", flag.ExitOnError)
	dry := fs.Bool("dry-run", false, "only log what would happen: write nothing, never start SAM")
	verbose := fs.Bool("v", false, "log every input and device change")
	fs.Parse(args)

	v, err := ini.Load(iniPath)
	if err != nil {
		return err
	}
	logf := func(string, ...any) {}
	if *verbose || *dry || !v.Bool("samquiet", true) {
		l := log.New(os.Stdout, "", log.Ltime)
		logf = func(f string, a ...any) { l.Printf(f, a...) }
	}

	cfg := watch.Config{
		SamDir:     samDir,
		OnScript:   onScript,
		Rules:      watch.IdleRules{Timeout: time.Duration(v.Int("samtimeout", 60)) * time.Second, MenuOnly: v.Bool("menuonly", true)},
		MouseInput: v.Bool("listenmouse", true),
		Ignore:     input.ParseIgnore(v["ignore_input_devices"]),
		DryRun:     *dry,
		Log:        logf,
	}
	if *dry {
		cfg.Activity = &watch.Memory{}
	} else {
		cfg.Activity = &watch.Files{Dir: tmpDir}
		unlock, err := lock(tmpDir + "/samd_watch.lock")
		if err != nil {
			return err
		}
		defer unlock()
	}
	logf("samd %s watching (samtimeout %s, menuonly %v, mouse %v, dry run %v)", version, cfg.Rules.Timeout, cfg.Rules.MenuOnly, cfg.MouseInput, *dry)

	ctx, cancel := signalContext()
	defer cancel()
	err = watch.New(cfg).Run(ctx)
	logf("watcher stopped")
	return err
}

// lock makes sure only one watcher runs. The lock is a flock on a file in
// /tmp, so it is released by the kernel even if samd is killed.
func lock(path string) (func(), error) {
	os.MkdirAll(tmpDir, 0o755)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			fmt.Println("samd watch is already running")
			os.Exit(0)
		}
		return nil, err
	}
	f.Truncate(0)
	fmt.Fprintf(f, "%d\n", os.Getpid())
	return func() { f.Close() }, nil
}

// cmdJoy replaces the two uses of MiSTer_SAM_joy.py in the controller setup
// menu.
func cmdJoy(args []string) error {
	if len(args) >= 1 && (args[0] == "set" || args[0] == "unset") {
		return cmdJoySet(args)
	}
	if len(args) >= 1 && args[0] == "keys" {
		return cmdJoyKeys(args[1:])
	}
	if len(args) == 2 && args[0] == "get" {
		return cmdJoyGet(args[1])
	}
	if len(args) >= 1 && args[0] == "all" {
		return cmdJoyAll(args[1:])
	}
	if len(args) == 1 && args[0] == "pads" {
		return cmdJoyPads()
	}
	if len(args) == 2 && args[0] == "labels" {
		return cmdJoyLabels(args[1])
	}
	if len(args) != 2 && !(len(args) == 3 && args[0] == "button") {
		usage()
	}
	node := args[1]
	switch args[0] {
	case "id":
		devs, err := input.Paths{}.LoadDevices()
		if err != nil {
			return err
		}
		d, ok := input.DeviceForNode(devs, node)
		if !ok {
			return fmt.Errorf("%s not found", node)
		}
		fmt.Println(d.ID())
		return nil
	case "button":
		ctx, cancel := signalContext()
		defer cancel()
		// An optional third argument: give up after that many seconds (the
		// menu's "skip": exit status 2, nothing printed).
		if len(args) == 3 {
			sec, err := strconv.Atoi(args[2])
			if err != nil || sec <= 0 {
				usage()
			}
			var c2 context.CancelFunc
			ctx, c2 = context.WithTimeout(ctx, time.Duration(sec)*time.Second)
			defer c2()
		}
		n, err := input.WaitButton(ctx, node, 20*time.Millisecond)
		if errors.Is(err, context.DeadlineExceeded) {
			os.Exit(2)
		}
		if err != nil {
			return err
		}
		fmt.Println(n)
		return nil
	}
	usage()
	return nil
}

func cmdDaemon(args []string) error {
	fs := flag.NewFlagSet("daemon", flag.ExitOnError)
	verbose := fs.Bool("v", false, "log to stdout")
	lists := fs.String("lists", "", "game list folder (default SAM_Gamelists; /tmp for a trial run)")
	fs.Parse(args)
	logf := func(string, ...any) {}
	if *verbose {
		l := log.New(os.Stdout, "", log.Ltime)
		logf = func(f string, a ...any) { l.Printf(f, a...) }
	}
	ctx, cancel := signalContext()
	defer cancel()
	d := daemon.New(daemon.Options{Version: version, Log: logf, Gamelists: *lists, Zaparoo: &zaparoo.Client{}})
	return d.Run(ctx, func() { logf("samd %s ready on %s", version, daemon.Socket) })
}

// cmdFind prints the games matching words: core, name and path, tab
// separated, best first.
func cmdFind(words string) int {
	rep, err := control.Call(daemon.Socket, control.Request{Cmd: "find", Text: words}, time.Minute) // a first search reads every list
	if err == nil && !rep.OK {
		err = errors.New(rep.Error)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "samd:", err)
		return 1
	}
	var res []search.Result
	json.Unmarshal(rep.Data, &res)
	for _, r := range res {
		fmt.Printf("%s\t%s\t%s\n", r.Core, r.Name, r.Path)
	}
	if len(res) == 0 {
		return 1
	}
	return 0
}

// cmdClient sends one command to the daemon and prints the answer.
func cmdClient(cmd string, args []string) int {
	req := control.Request{Cmd: cmd}
	if len(args) > 0 {
		req.Core = strings.ToLower(args[0])
	}
	deadline := 2 * time.Second
	switch cmd {
	case "stop":
		deadline = daemon.StopWait + 5*time.Second
	case "start", "launch", "next":
		// A start in a video mode lists archive.org first.
		deadline = time.Minute
	}
	rep, err := control.Call(daemon.Socket, req, deadline)
	if err != nil {
		fmt.Fprintln(os.Stderr, "samd:", err)
		return 1
	}
	if !rep.OK {
		fmt.Fprintln(os.Stderr, "samd:", rep.Error)
		return 1
	}
	if len(rep.Data) > 0 {
		fmt.Println(string(rep.Data))
	}
	if cmd == "start" {
		return waitStarted(func() (daemon.StatusData, error) {
			var st daemon.StatusData
			rep, err := control.Call(daemon.Socket, control.Request{Cmd: "status"}, 2*time.Second)
			if err == nil {
				err = json.Unmarshal(rep.Data, &st)
			}
			return st, err
		}, time.Now(), startWait, 250*time.Millisecond)
	}
	return 0
}

// startWait is how long `samd start` waits to see the first game (or why
// none could be launched) before it leaves SAM to it.
const startWait = 20 * time.Second

// waitStarted waits until SAM shows something, or stopped on an error after
// since (then it says why and returns 1: "no core has a playable game"
// would otherwise only reach the log).
func waitStarted(status func() (daemon.StatusData, error), since time.Time, wait, every time.Duration) int {
	for end := time.Now().Add(wait); time.Now().Before(end); time.Sleep(every) {
		st, err := status()
		switch {
		case err != nil:
			return 0 // the start was taken; the status is not ours to fail on
		case st.Active && st.Game != "":
			return 0
		case !st.Active && st.StoppedError != "" && st.StoppedAt >= since.Unix():
			fmt.Fprintln(os.Stderr, "samd: SAM stopped:", st.StoppedError)
			return 1
		}
	}
	return 0
}

// cmdJoySet writes one pad's buttons into sam_controllers.custom.json (the
// menu's "Set up gamepad buttons"), or takes the pad out (unset). Other
// pads' entries are kept as they are; the watcher reads the file again
// within seconds.
func cmdJoySet(args []string) error {
	dir := "/media/fat/Scripts/.MiSTer_SAM"
	if args[0] == "unset" {
		if len(args) != 2 {
			usage()
		}
		return input.UnsetCustom(dir, args[1])
	}
	if len(args) < 4 {
		usage()
	}
	buttons := map[string]int{}
	for _, kv := range args[3:] {
		k, v, ok := strings.Cut(kv, "=")
		n, err := strconv.Atoi(v)
		if !ok || err != nil || n < 0 {
			return fmt.Errorf("bad button %q", kv)
		}
		switch k {
		case "start", "next", "prev", "ignore", "mute", "favorite":
			buttons[k] = n
		default:
			return fmt.Errorf("unknown action %q", k)
		}
	}
	return input.SetCustom(dir, args[1], args[2], buttons)
}

// cmdJoyPads lists the pads SAM reads (no motion sensors, touchpads, light
// guns or virtual devices): node, vendor_product and name, tab separated.
func cmdJoyPads() error {
	devs, err := input.Paths{}.LoadDevices()
	if err != nil {
		return err
	}
	for _, p := range input.Pads(devs, input.Ignore{}) {
		fmt.Printf("%s\t%s\t%s\n", p.Node, p.Device.ID(), p.Device.Name)
	}
	return nil
}

// cmdJoyLabels lists a pad's buttons by the names of its MiSTer definition
// (MiSTer's "Define joystick buttons"): name and SAM's button number, tab
// separated, in MiSTer's order. The menu's gamepad setup picks from these:
// a press cannot be read from a script, as Main holds every input device
// while its menu (the Scripts screen) is open. Exit status 3: the pad has no
// MiSTer definition SAM can read and no gamepad buttons the kernel names.
func cmdJoyLabels(node string) error {
	devs, err := input.Paths{}.LoadDevices()
	if err != nil {
		return err
	}
	d, ok := input.DeviceForNode(devs, node)
	if !ok {
		return fmt.Errorf("%s not found", node)
	}
	names := input.ControlNames(node)
	if names == nil {
		os.Exit(3)
	}
	labels := input.MisterLabels("", d)
	if labels == nil {
		// Never defined in MiSTer's menu (Main then uses its own default):
		// the kernel's names.
		return printKernelLabels(d, names)
	}
	byLabel := map[string]int{}
	for i, code := range names.Buttons {
		if l, ok := labels[uint32(code)]; ok {
			if _, dup := byLabel[l]; !dup {
				byLabel[l] = i
			}
		}
	}
	n := 0
	for _, l := range input.MisterButtonLabels() {
		if i, ok := byLabel[l]; ok {
			fmt.Printf("%s\t%d\n", l, i)
			n++
		}
	}
	if n == 0 {
		os.Exit(3)
	}
	return nil
}

// printKernelLabels names a pad's buttons as the kernel does (a PlayStation
// pad's as on the pad: Cross, Circle, ...), for a pad with no MiSTer
// definition. Exit status 3 when it has none of the usual gamepad buttons.
func printKernelLabels(d input.Device, names *input.Names) error {
	n := 0
	for i, code := range names.Buttons {
		if l := input.PadButtonName(d.Vendor, code); l != "" {
			fmt.Printf("%s\t%d\n", l, i)
			n++
		}
	}
	if n == 0 {
		os.Exit(3)
	}
	return nil
}

// cmdJoyGet prints a pad's own buttons from the custom file (action and
// button number, tab separated). Exit status 3: the pad has no own setup.
func cmdJoyGet(id string) error {
	dir := "/media/fat/Scripts/.MiSTer_SAM"
	if !input.HasCustom(dir) {
		os.Exit(3)
	}
	m, err := input.LoadMappings(dir)
	if err != nil || !m.Has(id) || id == input.AllPadsID || id == input.KeyboardID {
		os.Exit(3)
	}
	p := m.For(id)
	for _, a := range input.Actions {
		if n, ok := p.Button[a]; ok {
			fmt.Printf("%s\t%d\n", a, n)
		}
	}
	return nil
}

// cmdJoyAll prints the setup every gamepad uses unless it has its own
// (action, button name, tab separated; empty when none is set), sets it
// (set start=Start next=Select [prev=L] [ignore=R]), or takes it out
// (reset: MiSTer's Start and Select again). The menu's gamepad setup uses it.
func cmdJoyAll(args []string) error {
	dir := "/media/fat/Scripts/.MiSTer_SAM"
	switch {
	case len(args) == 0:
		cur := input.LoadAllPads(dir)
		if cur == nil {
			return nil
		}
		for _, a := range input.Actions {
			fmt.Printf("%s\t%s\n", a, cur[a])
		}
		return nil
	case len(args) == 1 && args[0] == "labels":
		for _, l := range input.PadLabels() {
			fmt.Println(l)
		}
		return nil
	case len(args) == 1 && args[0] == "reset":
		return input.UnsetCustom(dir, input.AllPadsID)
	case args[0] == "set":
		labels := map[string]string{}
		for _, kv := range args[1:] {
			k, v, ok := strings.Cut(kv, "=")
			if !ok {
				return fmt.Errorf("bad button %q", kv)
			}
			labels[k] = v
		}
		return input.SetAllPads(dir, labels)
	}
	usage()
	return nil
}

// cmdJoyKeys prints the keyboard's SAM keys (action, keys, tab separated),
// sets them, or puts the defaults back (reset). The menu's Controls uses it.
func cmdJoyKeys(args []string) error {
	dir := "/media/fat/Scripts/.MiSTer_SAM"
	switch {
	case len(args) == 0:
		byAct := map[string][]string{}
		for k, t := range input.LoadKeys(dir) {
			byAct[t] = append(byAct[t], k)
		}
		for _, a := range [][2]string{{"start", "Start"}, {"next", "Next"}, {"prev", "Prev"}, {"ignore", "Ignore"}, {"mute", "Mute"}, {"favorite", "Favorite"}} {
			ks := byAct[a[1]]
			sort.Strings(ks)
			fmt.Printf("%s\t%s\n", a[0], strings.Join(ks, ","))
		}
		return nil
	case args[0] == "reset" && len(args) == 1:
		return input.UnsetCustom(dir, input.KeyboardID)
	case args[0] == "set":
		keys := map[string]string{}
		for _, kv := range args[1:] {
			k, v, ok := strings.Cut(kv, "=")
			if !ok {
				return fmt.Errorf("bad %q", kv)
			}
			keys[k] = v
		}
		return input.SetKeys(dir, keys)
	}
	usage()
	return nil
}

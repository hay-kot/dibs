package commands

// Flags holds global flags shared across all commands
type Flags struct {
	LogLevel string
	NoColor  bool
	Pprof       bool
	PprofAddr   string
	CPUProfile  string
	HeapProfile string
	LogFile  string
	ConfigFile string
	JSON bool
}

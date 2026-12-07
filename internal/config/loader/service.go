package loader

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/BurntSushi/toml"
	"go.uber.org/zap"

	"github.com/y3owk1n/neru/internal/config"
	"github.com/y3owk1n/neru/internal/derrors"
	"github.com/y3owk1n/neru/internal/domain/motion"
	"github.com/y3owk1n/neru/internal/domain/parity"
)

// validateAppConfigsHotkeys validates hotkeys in app_configs sections from raw config.
func validateAppConfigsHotkeys(
	modeName string,
	raw map[string]any,
	primary config.PrimaryModifierConfig,
) *config.LoadResult {
	var appConfigsRaw []any
	switch ac := raw["app_configs"].(type) {
	case []any:
		appConfigsRaw = ac
	case []map[string]any:
		for i := range ac {
			appConfigsRaw = append(appConfigsRaw, ac[i])
		}
	default:
		return nil
	}

	for idx, entry := range appConfigsRaw {
		appMap, isMap := entry.(map[string]any)
		if !isMap {
			continue
		}

		hotkeysRaw, hasHotkeys := appMap["hotkeys"]
		if !hasHotkeys {
			continue
		}

		err := validateRawHotkeyTable(
			fmt.Sprintf("%s.app_configs[%d].hotkeys", modeName, idx),
			hotkeysRaw,
			primary,
		)
		if err != nil {
			return &config.LoadResult{
				ValidationError: err,
				Config:          config.DefaultConfig(),
				Written:         config.DefaultConfigForDecoding(),
			}
		}
	}

	return nil
}

// isBuiltInGlobalModeAction matches single built-in global mode commands.
func isBuiltInGlobalModeAction(actions []string) (string, bool) {
	if len(actions) != 1 {
		return "", false
	}

	parts := strings.Fields(strings.TrimSpace(actions[0]))
	if len(parts) == 0 {
		return "", false
	}

	switch parts[0] {
	case config.ModeNameHints,
		config.ModeNameGrid,
		config.ModeNameRecursiveGrid,
		config.ModeNameBisect,
		config.ModeNameVim,
		config.ModeNameScroll:
		return parts[0], true
	default:
		return "", false
	}
}

// removeBindingsForSingleAction removes bindings for one built-in mode action.
func removeBindingsForSingleAction(bindings map[string][]string, action string) {
	for key, existingActions := range bindings {
		existingAction, ok := isBuiltInGlobalModeAction(existingActions)
		if ok && existingAction == action {
			delete(bindings, key)
		}
	}
}

// removeLauncherBindingsForDisabledModes removes launcher keybindings for modes
// that are explicitly disabled in the config.
func removeLauncherBindingsForDisabledModes(cfg *config.Config) {
	modeActions := map[string]bool{
		config.ModeNameHints:         cfg.Hints.Enabled,
		config.ModeNameGrid:          cfg.Grid.Enabled,
		config.ModeNameRecursiveGrid: cfg.RecursiveGrid.Enabled,
		config.ModeNameBisect:        cfg.Bisect.Enabled,
		config.ModeNameVim:           cfg.Vim.Enabled,
	}

	for key, actions := range cfg.Hotkeys.Bindings {
		action, ok := isBuiltInGlobalModeAction(actions)
		if !ok {
			continue
		}

		if modeEnabled, found := modeActions[action]; found && !modeEnabled {
			delete(cfg.Hotkeys.Bindings, key)
		}
	}
}

// parseRawHotkeyActions parses a raw TOML hotkey value into actions.
func parseRawHotkeyActions(fieldName string, value any) ([]string, error) {
	switch val := value.(type) {
	case string:
		return []string{val}, nil
	case []any:
		actions := make([]string, 0, len(val))
		for _, actionValue := range val {
			actionStr, ok := actionValue.(string)
			if !ok {
				return nil, derrors.Newf(
					derrors.CodeInvalidConfig,
					"%s must be a string or array of strings",
					fieldName,
				)
			}

			actions = append(actions, actionStr)
		}

		return actions, nil
	default:
		return nil, derrors.Newf(
			derrors.CodeInvalidConfig,
			"%s must be a string or array of strings",
			fieldName,
		)
	}
}

func validateRawHotkeyTable(
	fieldName string,
	rawTable any,
	primary config.PrimaryModifierConfig,
) error {
	hotkeyMap, ok := rawTable.(map[string]any)
	if !ok {
		return derrors.Newf(
			derrors.CodeInvalidConfig,
			"%s must be a TOML table, got %T",
			fieldName,
			rawTable,
		)
	}

	// Sorted so the error reports the same pair each run.
	keys := slices.Sorted(maps.Keys(hotkeyMap))

	seenRaw := make(map[string]string, len(hotkeyMap))
	for _, key := range keys {
		norm := primary.NormalizeKey(key)
		if prev, dup := seenRaw[norm]; dup {
			return derrors.Newf(
				derrors.CodeInvalidConfig,
				"%s has duplicate bindings (%q and %q normalize to the same key)",
				fieldName,
				prev,
				key,
			)
		}

		seenRaw[norm] = key
	}

	return nil
}

// AlertProvider shows native system alerts. It breaks the import cycle
// between config and ports.
type AlertProvider interface {
	ShowAlert(ctx context.Context, title, message string) error
}

// safeSendConfig sends cfg without blocking. It returns false if the channel
// is full or closed.
func safeSendConfig(channel chan<- *config.Config, cfg *config.Config) bool {
	sent := true
	func() {
		defer func() {
			if r := recover(); r != nil {
				// A watcher's context was canceled after the watchers were
				// copied, so its channel closed. Expected.
				sent = false
			}
		}()

		select {
		case channel <- cfg:
		default:
			// Channel full.
			sent = false
		}
	}()

	return sent
}

// Service holds the running config with locked access and change
// notifications.
type Service struct {
	config *config.Config
	// written is config before derivation (see [config.LoadResult.Written]).
	// It changes with config under mu, so `neru config set` never derives from
	// a stale copy. Nil until a load or WithWritten sets it.
	written       *config.Config
	path          string
	mu            sync.RWMutex
	watchers      []chan<- *config.Config
	logger        *zap.Logger
	alertProvider AlertProvider
	// alertShowing allows one validation alert at a time, so repeated failed
	// reloads don't stack modal dialogs and goroutines.
	alertShowing atomic.Bool

	// defaults is LoadWithValidation's starting config.
	// config.DefaultConfigForDecoding() unless a test calls WithDefaults.
	defaults *config.Config

	// backendInert reports written settings the display backend can't honor.
	// It's finer than InertWords' platform column. Nil means none. Backend
	// detection lives in an adapter, so it's injected (see WithBackendInert).
	backendInert func(*config.Config, config.Written) parity.Declaration
}

// NewService creates a new configuration service.
func NewService(
	cfg *config.Config,
	path string,
	logger *zap.Logger,
	alertProvider AlertProvider,
) *Service {
	if cfg == nil {
		cfg = config.DefaultConfig()
	}

	if logger == nil {
		logger = zap.NewNop()
	}

	return &Service{
		config:        cfg,
		defaults:      config.DefaultConfigForDecoding(),
		path:          path,
		logger:        logger.Named("config"),
		alertProvider: alertProvider,
	}
}

// WithBackendInert sets the backend inert check LoadWithValidation warns
// with. The only one is [config.X11InertWords], passed by the composition
// roots on X11 and by tests.
func (s *Service) WithBackendInert(
	inert func(*config.Config, config.Written) parity.Declaration,
) *Service {
	s.backendInert = inert

	return s
}

// WithDefaults sets the base defaults used by LoadWithValidation, for tests
// that override the platform default hotkeys.
func (s *Service) WithDefaults(cfg *config.Config) *Service {
	if cfg != nil {
		s.defaults = cfg
	}

	return s
}

// WithWritten sets the written form of the config the service was built
// with. The daemon loads once at startup and passes both to the app.
func (s *Service) WithWritten(cfg *config.Config) *Service {
	if cfg != nil {
		s.written = cfg
	}

	return s
}

// Written returns the config the running one was derived from. Field changes
// apply to it (see [config.LoadResult.Written]). Without one it returns the
// running config, and derived values aren't inferred again.
func (s *Service) Written() *config.Config {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if s.written == nil {
		return s.config
	}

	return s.written
}

// FindConfigFile searches for a configuration file in standard locations.
// Returns the path to the config file, or an empty string if not found.
func (s *Service) FindConfigFile() string {
	// Preferred config directory first (XDG_CONFIG_HOME, %APPDATA% on
	// Windows, or ~/.config).
	preferredDir := ""

	configDir, dirErr := config.DefaultConfigDir()
	if dirErr == nil {
		preferredDir = configDir

		path := filepath.Join(configDir, "config.toml")
		if found := s.tryConfigPath(path); found != "" {
			return found
		}
	} else {
		s.logger.Warn("Failed to determine config directory", zap.Error(dirErr))
	}

	homeDir, homeErr := os.UserHomeDir()
	if homeErr != nil {
		s.logger.Warn("Failed to get user home directory", zap.Error(homeErr))
	}

	// Also check ~/.config/neru when it isn't the preferred directory, so
	// shared dotfiles work on Windows and with a custom XDG_CONFIG_HOME.
	if homeErr == nil {
		dotConfigDir := filepath.Join(homeDir, ".config", "neru")
		if dotConfigDir != preferredDir {
			path := filepath.Join(dotConfigDir, "config.toml")
			if found := s.tryConfigPath(path); found != "" {
				return found
			}
		}
	}

	// Legacy location.
	if homeErr == nil {
		path := filepath.Join(homeDir, ".neru.toml")
		if found := s.tryConfigPath(path); found != "" {
			return found
		}
	}

	// Current directory.
	if found := s.tryConfigPath("neru.toml"); found != "" {
		return found
	}

	if found := s.tryConfigPath("config.toml"); found != "" {
		return found
	}

	return ""
}

// LoadAndApply loads configuration and applies it to the service.
func (s *Service) LoadAndApply(path string) error {
	loadResult := s.LoadWithValidation(path)

	if loadResult.ValidationError != nil {
		return loadResult.ValidationError
	}

	s.mu.Lock()
	s.config = loadResult.Config
	s.written = loadResult.Written
	s.path = loadResult.ConfigPath
	s.mu.Unlock()

	return nil
}

// Get returns the current configuration. Safe for concurrent use.
func (s *Service) Get() *config.Config {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.config
}

// Animation returns the smooth cursor and scroll settings of the current
// configuration, and false when none is loaded. The method value is the
// motion.AnimationSource the platform adapters read on each move.
func (s *Service) Animation() (motion.Animation, bool) {
	cfg := s.Get()
	if cfg == nil {
		return motion.Animation{}, false
	}

	return motion.Animation{
		Cursor: motion.SmoothCursor(cfg.SmoothCursor),
		Scroll: motion.SmoothScroll(cfg.SmoothScroll),
	}, true
}

// Path returns the configuration file path.
func (s *Service) Path() string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.path
}

// GetConfigPath is an alias for Path for compatibility.
func (s *Service) GetConfigPath() string {
	return s.Path()
}

// Reload reloads the configuration from the specified path.
func (s *Service) Reload(ctx context.Context, path string) error {
	loadResult := s.LoadWithValidation(path)

	if loadResult.ValidationError != nil {
		return loadResult.ValidationError
	}

	s.mu.Lock()
	s.config = loadResult.Config
	s.written = loadResult.Written
	s.path = loadResult.ConfigPath
	watchers := make([]chan<- *config.Config, len(s.watchers))
	copy(watchers, s.watchers)
	s.mu.Unlock()

	for _, watcher := range watchers {
		if !safeSendConfig(watcher, loadResult.Config) {
			s.logger.Debug("Watcher channel full, skipping notification")

			continue
		}

		select {
		case <-ctx.Done():
			return derrors.WrapContextCanceled(ctx, "notify config watchers")
		default:
		}
	}

	return nil
}

// ReloadConfig reloads the configuration from the specified path (compatibility wrapper).
func (s *Service) ReloadConfig(path string) error {
	return s.Reload(context.Background(), path)
}

// Watch returns a channel that receives configuration updates.
// The channel is closed when the context is canceled.
func (s *Service) Watch(ctx context.Context) <-chan *config.Config {
	channel := make(chan *config.Config, 1)

	s.mu.Lock()
	s.watchers = append(s.watchers, channel)
	s.mu.Unlock()

	// Send the current config now.
	channel <- s.Get()

	go func() {
		<-ctx.Done()

		s.mu.Lock()
		defer s.mu.Unlock()

		for i, w := range s.watchers {
			if w == channel {
				s.watchers = append(s.watchers[:i], s.watchers[i+1:]...)

				break
			}
		}

		// The contract says the channel closes.
		close(channel)
	}()

	return channel
}

// Update validates and sets the configuration (for testing/internal use).
// written is what cfg was derived from and is required. Pass cfg for both if
// there is no separate written form.
func (s *Service) Update(cfg, written *config.Config) error {
	validateErr := cfg.Validate()
	if validateErr != nil {
		return validateErr
	}

	s.mu.Lock()
	s.config = cfg
	s.written = written
	watchers := make([]chan<- *config.Config, len(s.watchers))
	copy(watchers, s.watchers)
	s.mu.Unlock()

	for _, watcher := range watchers {
		if !safeSendConfig(watcher, cfg) {
			s.logger.Debug("Watcher channel full, skipping notification")
		}
		// Synchronous, so no context check.
	}

	return nil
}

// Replace swaps the in-memory config without validation or watcher
// notification. Use only when callers manage consistency themselves
// (e.g. --no-reload batches multiple changes before a final reload).
//
// written is required, as in Update. Each --no-reload change derives from the
// previous one's written config.
func (s *Service) Replace(cfg, written *config.Config) {
	s.mu.Lock()
	s.config = cfg
	s.written = written
	s.mu.Unlock()
}

// SaveOverrideField writes one field change into the override file. It does
// nothing if the daemon has no config path.
func (s *Service) SaveOverrideField(key, value string) error {
	s.mu.RLock()
	configPath := s.path
	s.mu.RUnlock()

	if configPath == "" {
		return nil
	}

	overridePath := OverridePath(configPath)

	overrides := make(map[string]any)

	_, decodeErr := toml.DecodeFile(overridePath, &overrides)
	if decodeErr != nil && !os.IsNotExist(decodeErr) {
		return derrors.Wrap(
			decodeErr,
			derrors.CodeConfigIOFailed,
			"failed to read existing overrides",
		)
	}

	// Get the typed value by setting it on a scratch Config and reading it
	// back.
	scratch := &config.Config{}

	setErr := SetField(scratch, key, value)
	if setErr != nil {
		return setErr
	}

	typedVal, valErr := getFieldValue(scratch, key)
	if valErr != nil {
		return valErr
	}

	setNestedMapValue(overrides, key, typedVal)

	saveErr := SaveOverride(overridePath, overrides)
	if saveErr != nil {
		return saveErr
	}

	// The value may be an exec command line, so log only its length.
	s.logger.Debug("Config override persisted",
		zap.String("key", key),
		zap.Int("value_length", len(value)),
		zap.String("override_path", overridePath))

	return nil
}

// RemoveOverrideField removes one field from the override file. The next
// reload reverts it to the config file or default value.
func (s *Service) RemoveOverrideField(key string) error {
	s.mu.RLock()
	configPath := s.path
	s.mu.RUnlock()

	if configPath == "" {
		return nil
	}

	overridePath := OverridePath(configPath)

	overrides := make(map[string]any)

	_, decodeErr := toml.DecodeFile(overridePath, &overrides)
	if decodeErr != nil && !os.IsNotExist(decodeErr) {
		return derrors.Wrap(
			decodeErr,
			derrors.CodeConfigIOFailed,
			"failed to read existing overrides",
		)
	}

	deleteNestedMapValue(overrides, key)

	saveErr := SaveOverride(overridePath, overrides)
	if saveErr != nil {
		return saveErr
	}

	s.logger.Info("Config override removed",
		zap.String("key", key),
		zap.String("override_path", overridePath))

	return nil
}

// tryConfigPath returns path if it exists, else "".
func (s *Service) tryConfigPath(path string) string {
	_, err := os.Stat(path)
	if err == nil {
		return path
	}

	if !os.IsNotExist(err) {
		s.logger.Warn("Failed to check config file",
			zap.String("path", path),
			zap.Error(err))
	}

	return ""
}

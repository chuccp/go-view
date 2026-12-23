package device

import "context"

// WiFiAdapter is the system Wi-Fi status adapter.
type WiFiAdapter interface {
	Supported() bool
	Status() (WiFiStatus, error)
}

// BluetoothAdapter is the system Bluetooth status adapter.
type BluetoothAdapter interface {
	Supported() bool
	Status() (BluetoothStatus, error)
}

// CameraAdapter is the camera enumeration and permission adapter.
type CameraAdapter interface {
	Supported() bool
	List() ([]MediaDevice, error)
	Permission() (PermissionState, error)
	RequestPermission(ctx context.Context) (PermissionState, error)
}

// MicrophoneAdapter is the microphone enumeration and permission adapter.
type MicrophoneAdapter interface {
	Supported() bool
	List() ([]MediaDevice, error)
	Permission() (PermissionState, error)
	RequestPermission(ctx context.Context) (PermissionState, error)
}

// AudioOutputAdapter is the audio output enumeration adapter.
type AudioOutputAdapter interface {
	Supported() bool
	List() ([]MediaDevice, error)
}

// NewWiFiAdapter returns the Wi-Fi adapter backed by manager.
func NewWiFiAdapter(manager *Manager) WiFiAdapter {
	return wifiAdapter{manager: orNewManager(manager)}
}

// NewBluetoothAdapter returns the Bluetooth adapter backed by manager.
func NewBluetoothAdapter(manager *Manager) BluetoothAdapter {
	return bluetoothAdapter{manager: orNewManager(manager)}
}

// NewCameraAdapter returns the camera adapter backed by manager.
func NewCameraAdapter(manager *Manager) CameraAdapter {
	return cameraAdapter{manager: orNewManager(manager)}
}

// NewMicrophoneAdapter returns the microphone adapter backed by manager.
func NewMicrophoneAdapter(manager *Manager) MicrophoneAdapter {
	return microphoneAdapter{manager: orNewManager(manager)}
}

// NewAudioOutputAdapter returns the audio output adapter backed by manager.
func NewAudioOutputAdapter(manager *Manager) AudioOutputAdapter {
	return audioOutputAdapter{manager: orNewManager(manager)}
}

func orNewManager(manager *Manager) *Manager {
	if manager == nil {
		return NewManager()
	}
	return manager
}

type wifiAdapter struct {
	manager *Manager
}

func (c wifiAdapter) Status() (WiFiStatus, error) { return c.manager.WiFi() }

func (c wifiAdapter) Supported() bool {
	status, err := c.Status()
	return err == nil && status.Supported
}

type bluetoothAdapter struct {
	manager *Manager
}

func (c bluetoothAdapter) Status() (BluetoothStatus, error) { return c.manager.Bluetooth() }

func (c bluetoothAdapter) Supported() bool {
	status, err := c.Status()
	return err == nil && status.Supported
}

type cameraAdapter struct {
	manager *Manager
}

func (c cameraAdapter) Supported() bool {
	_, err := c.List()
	return err == nil
}

func (c cameraAdapter) List() ([]MediaDevice, error) { return c.manager.Cameras() }

func (c cameraAdapter) Permission() (PermissionState, error) {
	return c.manager.CameraPermission()
}

func (c cameraAdapter) RequestPermission(ctx context.Context) (PermissionState, error) {
	return c.manager.RequestCameraPermission(ctx)
}

type microphoneAdapter struct {
	manager *Manager
}

func (c microphoneAdapter) Supported() bool {
	_, err := c.List()
	return err == nil
}

func (c microphoneAdapter) List() ([]MediaDevice, error) { return c.manager.Microphones() }

func (c microphoneAdapter) Permission() (PermissionState, error) {
	return c.manager.MicrophonePermission()
}

func (c microphoneAdapter) RequestPermission(ctx context.Context) (PermissionState, error) {
	return c.manager.RequestMicrophonePermission(ctx)
}

type audioOutputAdapter struct {
	manager *Manager
}

func (c audioOutputAdapter) Supported() bool {
	_, err := c.List()
	return err == nil
}

func (c audioOutputAdapter) List() ([]MediaDevice, error) { return c.manager.AudioOutputs() }

var (
	_ WiFiAdapter        = wifiAdapter{}
	_ BluetoothAdapter   = bluetoothAdapter{}
	_ CameraAdapter      = cameraAdapter{}
	_ MicrophoneAdapter  = microphoneAdapter{}
	_ AudioOutputAdapter = audioOutputAdapter{}
)

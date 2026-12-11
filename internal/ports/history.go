package ports

type StoredVersion struct {
	Name string
	Size int64
}

type History interface {
	List(key string) ([]StoredVersion, error)
	Read(key, name string) ([]byte, error)
	Write(key, name string, data []byte) error
	Remove(key, name string) error
	Move(from, to string) error
	Label(key, origin string) error
	Origins() map[string]string
	Strays(key string) []string
	SetStrays(key string, origins []string) error
	Drop(key string) error
	Dir() string
}

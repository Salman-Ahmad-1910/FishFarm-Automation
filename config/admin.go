package config

import "os"

// AdminKey returns the key required to change alarm limits (ADMIN_KEY in .env).
// Read lazily so it works after godotenv has loaded the .env file.
func AdminKey() string {
	return os.Getenv("ADMIN_KEY")
}

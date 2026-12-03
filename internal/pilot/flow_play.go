//go:build play

package pilot

// playBuild: the build for Google Play does every task by fixed steps
// (Flow) and never calls a model.
const playBuild = true

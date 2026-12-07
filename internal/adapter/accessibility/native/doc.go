// Package native is the accessibility client built on each OS's API. The shell
// (client.go, query.go) uses Element, ElementInfo, TreeNode and TreeOptions,
// which a build-tagged backend_<os>.go binds to the platform package.
package native

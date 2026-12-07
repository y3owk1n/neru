//
//  process.h
//  Neru
//
//  Copyright © 2025 Neru. All rights reserved.
//

#ifndef PROCESS_H
#define PROCESS_H

/// Start path with one argument via posix_spawn. stdin and stdout come from the
/// given descriptors, stderr goes to /dev/null, and the child inherits no other
/// descriptor and no blocked or caught signals. posix_spawn over fork because
/// macOS keeps counting copy-on-write pages as shared after they're freed.
/// @param path Executable to start
/// @param arg Its one argument
/// @param stdinFd Descriptor the child reads as stdin
/// @param stdoutFd Descriptor the child writes as stdout
/// @param pid Receives the child's process ID
/// @return 0 on success, or the errno posix_spawn failed with
int NeruSpawnPiped(const char *path, const char *arg, int stdinFd, int stdoutFd, int *pid);

#endif /* PROCESS_H */

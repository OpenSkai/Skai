// Resolve the app beside this binary, even when invoked through a symlink.
#include <limits.h>
#include <mach-o/dyld.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>

int main(void) {
    char path[PATH_MAX], resolved[PATH_MAX];
    uint32_t size = sizeof path;
    if (_NSGetExecutablePath(path, &size) != 0 || !realpath(path, resolved)) {
        fputs("Cannot locate the Skyra Planets launcher.\n", stderr);
        return 1;
    }
    char *name = strrchr(resolved, '/') + 1;
    if (strlcpy(name, "Skyra Planets.app", sizeof resolved - (name - resolved))
        >= sizeof resolved - (name - resolved)) {
        fputs("Skyra Planets path too long.\n", stderr);
        return 1;
    }
    execl("/usr/bin/open", "open", resolved, (char *)NULL);
    perror("Cannot open Skyra Planets");
    return 1;
}

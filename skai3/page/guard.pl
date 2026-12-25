#!/usr/bin/perl
# guard.pl SECONDS COMMAND…   runs it in a process group of its own, and ends all of the group when the time is up
use strict;
my $s = shift @ARGV;
my $pid = fork();
if (!$pid) { setpgrp(0, 0); exec @ARGV; exit 127 }
my $late = 0;
$SIG{ALRM} = sub { $late = 1; kill 'KILL', -$pid };
alarm $s;
waitpid($pid, 0);
my $code = $?;
kill 'KILL', -$pid;
print STDERR "guard: stopped after $s seconds\n" if $late;
exit($late ? 124 : $code & 127 ? 1 : $code >> 8);

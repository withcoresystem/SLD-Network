package main

import "syscall"

type cpuUsage struct {
	userMS   int64
	systemMS int64
}

func readRusage() (cpuUsage, error) {
	var ru syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &ru); err != nil {
		return cpuUsage{}, err
	}
	return cpuUsage{
		userMS:   ru.Utime.Sec*1000 + ru.Utime.Usec/1000,
		systemMS: ru.Stime.Sec*1000 + ru.Stime.Usec/1000,
	}, nil
}

package wasi

// utimeOmit, as a timestamp's nanoseconds, leaves that time unchanged:
// UTIME_OMIT of <sys/stat.h>, which x/sys/unix does not define here.
const utimeOmit = -2

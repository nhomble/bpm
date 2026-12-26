#include <stdint.h>

// Starts capturing everything the system plays. Returns 0, or an OSStatus with
// *stage naming the call that failed.
int32_t tap_start(double *sample_rate, const char **stage);
// Copies up to max mono samples into out and returns how many were copied.
int32_t tap_read(float *out, int32_t max);

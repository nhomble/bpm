#import <CoreAudio/AudioHardwareTapping.h>
#import <CoreAudio/CATapDescription.h>
#import <CoreAudio/CoreAudio.h>
#import <Foundation/Foundation.h>
#include <stdatomic.h>
#include "tap_darwin.h"

// Single-producer (audio thread), single-consumer (tap_read) ring buffer.
#define RING (1u << 17)
static float ring[RING];
static _Atomic uint32_t head, tail;

static AudioObjectID tap = kAudioObjectUnknown, device = kAudioObjectUnknown;
static AudioDeviceIOProcID proc;

static OSStatus on_audio(AudioObjectID dev, const AudioTimeStamp *now, const AudioBufferList *in,
                         const AudioTimeStamp *in_time, AudioBufferList *out,
                         const AudioTimeStamp *out_time, void *ctx) {
  if (in->mNumberBuffers == 0) return noErr;
  // The output device's own inputs, if any, come first; the tap is last.
  AudioBuffer buf = in->mBuffers[in->mNumberBuffers - 1];
  if (!buf.mData || buf.mNumberChannels == 0) return noErr;
  const float *data = buf.mData;
  uint32_t ch = buf.mNumberChannels, frames = buf.mDataByteSize / sizeof(float) / ch;
  uint32_t h = atomic_load_explicit(&head, memory_order_relaxed);
  uint32_t t = atomic_load_explicit(&tail, memory_order_acquire);
  for (uint32_t i = 0; i < frames && h - t < RING; i++, h++) {
    float sum = 0;
    for (uint32_t c = 0; c < ch; c++) sum += data[i * ch + c];
    ring[h % RING] = sum / ch;
  }
  atomic_store_explicit(&head, h, memory_order_release);
  return noErr;
}

int32_t tap_start(double *sample_rate, const char **stage) {
  @autoreleasepool {
    AudioObjectPropertyAddress addr = {kAudioHardwarePropertyDefaultOutputDevice,
                                       kAudioObjectPropertyScopeGlobal,
                                       kAudioObjectPropertyElementMain};
    AudioObjectID output = kAudioObjectUnknown;
    UInt32 size = sizeof(output);
    *stage = "find output device";
    OSStatus err = AudioObjectGetPropertyData(kAudioObjectSystemObject, &addr, 0, NULL, &size, &output);
    if (err) return err;

    CFStringRef uid = NULL;
    size = sizeof(uid);
    addr.mSelector = kAudioDevicePropertyDeviceUID;
    err = AudioObjectGetPropertyData(output, &addr, 0, NULL, &size, &uid);
    if (err) return err;
    NSString *output_uid = CFBridgingRelease(uid);

    CATapDescription *desc = [[CATapDescription alloc] initStereoGlobalTapButExcludeProcesses:@[]];
    desc.name = @"bpm";
    desc.privateTap = YES;
    *stage = "create tap";
    err = AudioHardwareCreateProcessTap(desc, &tap);
    if (err) return err;

    NSDictionary *aggregate = @{
      @kAudioAggregateDeviceNameKey : @"bpm",
      @kAudioAggregateDeviceUIDKey : [[NSUUID UUID] UUIDString],
      @kAudioAggregateDeviceIsPrivateKey : @YES,
      @kAudioAggregateDeviceMainSubDeviceKey : output_uid,
      @kAudioAggregateDeviceSubDeviceListKey : @[ @{@kAudioSubDeviceUIDKey : output_uid} ],
      @kAudioAggregateDeviceTapAutoStartKey : @YES,
      @kAudioAggregateDeviceTapListKey : @[ @{
        @kAudioSubTapUIDKey : desc.UUID.UUIDString,
        @kAudioSubTapDriftCompensationKey : @YES,
      } ],
    };
    *stage = "create aggregate device";
    err = AudioHardwareCreateAggregateDevice((__bridge CFDictionaryRef)aggregate, &device);
    if (err) return err;
    // Samples arrive at the aggregate device's rate, which follows the output
    // device and can differ from the rate in the tap's own format.
    size = sizeof(*sample_rate);
    addr.mSelector = kAudioDevicePropertyNominalSampleRate;
    *stage = "read sample rate";
    err = AudioObjectGetPropertyData(device, &addr, 0, NULL, &size, sample_rate);
    if (err) return err;
    *stage = "create IO proc";
    err = AudioDeviceCreateIOProcID(device, on_audio, NULL, &proc);
    if (err) return err;
    *stage = "start device";
    return AudioDeviceStart(device, proc);
  }
}

int32_t tap_read(float *out, int32_t max) {
  uint32_t t = atomic_load_explicit(&tail, memory_order_relaxed);
  uint32_t h = atomic_load_explicit(&head, memory_order_acquire);
  int32_t n = 0;
  for (; n < max && t != h; n++, t++) out[n] = ring[t % RING];
  atomic_store_explicit(&tail, t, memory_order_release);
  return n;
}

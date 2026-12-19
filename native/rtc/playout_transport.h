#ifndef MICDROP_RTC_PLAYOUT_TRANSPORT_H
#define MICDROP_RTC_PLAYOUT_TRANSPORT_H
#include <algorithm>
#include <array>
#include <cstddef>
#include <cstdint>

namespace micdrop {
// Deafen only this peer. The capture block can still be in use by other peers.
template<typename Transport>
void SendStereo10ms(Transport* transport, const int16_t* samples, bool muted) {
  static constexpr std::array<int16_t, 960> kSilence{};
  uint32_t level = 0;
  // WebRTC expects bytes per frame here (16-bit * stereo), not per channel.
  transport->RecordedDataIsAvailable(muted ? kSilence.data() : samples, 480, 4, 2, 48000, 0, 0, 0, false, level);
}

// AudioTransport requests frames but returns a count of interleaved int16
// samples. Its historical bytes-per-sample argument is actually bytes per
// frame. See the pinned audio/audio_transport_impl.cc, NeedMorePlayData().
template<typename Transport>
bool PullStereo10ms(Transport* transport, int16_t* samples, size_t& frames) {
  frames = 0;
  std::fill(samples, samples + 960, 0);
  if (!transport) return true;
  size_t count = 0;
  int64_t elapsed = 0, ntp = 0;
  if (transport->NeedMorePlayData(480, 4, 2, 48000, samples, count, &elapsed, &ntp) != 0 ||
      count > 960 || count % 2 != 0) return false;
  std::fill(samples + count, samples + 960, 0);
  frames = count / 2;
  return true;
}
}  // namespace micdrop
#endif

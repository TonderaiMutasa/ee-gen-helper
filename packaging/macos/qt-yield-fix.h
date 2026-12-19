/* Included before every FET source file when building fet-cl on Mac.
   Qt 6.10's qyieldcpu.h calls __yield() on Apple chips without including <arm_acle.h>, which the current Xcode
   refuses ("implicitly declaring library function '__yield'"). Including it first fixes that; Intel is unaffected. */
#if defined(__aarch64__) || defined(__arm64__)
#include <arm_acle.h>
#endif

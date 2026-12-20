#ifndef AKKEE_CUDA_H
#define AKKEE_CUDA_H

#include <stdint.h>

#if defined(_WIN32)
#define AKKEE_API __declspec(dllexport)
#else
#define AKKEE_API __attribute__((visibility("default")))
#endif

#ifdef __cplusplus
extern "C" {
#endif

AKKEE_API int akkee_init(int w, int h);

AKKEE_API int akkee_upload_mesh(const float* pos, const float* nrm, int ntri);

AKKEE_API int akkee_render(const float* mvp, const float* light, float ambient,
                 uint32_t base, uint32_t bg, uint32_t* out);

AKKEE_API int akkee_device_info(char* buf, int n);

AKKEE_API int akkee_last_error(char* buf, int n);

AKKEE_API void akkee_shutdown(void);

#ifdef __cplusplus
}
#endif

#endif

#include <cuda_runtime.h>
#include <stdint.h>
#include <stdio.h>

#include "akkee_cuda.h"

#define AK_API extern "C" AKKEE_API

#define AK_MAX_ERR 512
#define AK_BLOCK 256

static float*    g_pos  = nullptr;
static float*    g_nrm  = nullptr;
static float4*   g_clip = nullptr;
static float*    g_ity  = nullptr;
static int       g_ntri = 0;

static unsigned long long* g_pix = nullptr;
static uint32_t*           g_out = nullptr;
static int                 g_w = 0, g_h = 0;

static bool g_have_device = false;

static char g_err[AK_MAX_ERR] = {0};
static char g_info[256]       = {0};

static int ak_fail(const char* what, cudaError_t e) {
    snprintf(g_err, AK_MAX_ERR, "%s: %s", what, cudaGetErrorString(e));
    return -1;
}

static int ak_msg(const char* msg) {
    snprintf(g_err, AK_MAX_ERR, "%s", msg);
    return -1;
}

__device__ __forceinline__ uint32_t shade_px(uint32_t base, float ity) {
    ity = fminf(fmaxf(ity, 0.0f), 1.0f);
    uint32_t r = (uint32_t)((float)(base & 0xFFu) * ity);
    uint32_t g = (uint32_t)((float)((base >> 8) & 0xFFu) * ity);
    uint32_t b = (uint32_t)((float)((base >> 16) & 0xFFu) * ity);
    uint32_t a = (base >> 24) & 0xFFu;
    return r | (g << 8) | (b << 16) | (a << 24);
}

struct AkMat4 {
    float m[16];
};

__global__ void vs_kernel(const float* __restrict__ pos,
                          const float* __restrict__ nrm,
                          AkMat4 mvp,
                          float lx, float ly, float lz,
                          float ambient,
                          int nverts, int w, int h,
                          float4* __restrict__ out,
                          float* __restrict__ ity) {
    const int i = blockIdx.x * blockDim.x + threadIdx.x;
    if (i >= nverts) return;

    const float px = pos[i * 3 + 0];
    const float py = pos[i * 3 + 1];
    const float pz = pos[i * 3 + 2];

    const float* m = mvp.m;
    const float cx = m[0] * px + m[1] * py + m[2]  * pz + m[3];
    const float cy = m[4] * px + m[5] * py + m[6]  * pz + m[7];
    const float cz = m[8] * px + m[9] * py + m[10] * pz + m[11];
    const float cw = m[12] * px + m[13] * py + m[14] * pz + m[15];

    float4 v;
    v.w = cw;
    if (cw > 1e-5f) {
        const float inv = 1.0f / cw;
        const float ndcX = cx * inv;
        const float ndcY = cy * inv;
        const float ndcZ = cz * inv;
        v.x = (ndcX * 0.5f + 0.5f) * (float)w;
        v.y = (1.0f - (ndcY * 0.5f + 0.5f)) * (float)h;
        v.z = ndcZ * 0.5f + 0.5f;
    } else {
        v.x = 0.0f;
        v.y = 0.0f;
        v.z = 0.0f;
    }
    out[i] = v;

    const float nx = nrm[i * 3 + 0];
    const float ny = nrm[i * 3 + 1];
    const float nz = nrm[i * 3 + 2];

    const float d = fabsf(nx * lx + ny * ly + nz * lz);
    ity[i] = ambient + (1.0f - ambient) * d;
}

__global__ void raster_kernel(const float4* __restrict__ v,
                              const float* __restrict__ ity,
                              int ntri, int w, int h,
                              uint32_t base,
                              unsigned long long* __restrict__ pix) {
    const int t = blockIdx.x;
    if (t >= ntri) return;

    const float4 a = v[t * 3 + 0];
    const float4 b = v[t * 3 + 1];
    const float4 c = v[t * 3 + 2];

    if (a.w <= 1e-5f || b.w <= 1e-5f || c.w <= 1e-5f) return;

    const float minx = fminf(a.x, fminf(b.x, c.x));
    const float maxx = fmaxf(a.x, fmaxf(b.x, c.x));
    const float miny = fminf(a.y, fminf(b.y, c.y));
    const float maxy = fmaxf(a.y, fmaxf(b.y, c.y));

    int x0 = (int)floorf(minx);
    if (x0 < 0) x0 = 0;
    int x1 = (int)ceilf(maxx);
    if (x1 > w - 1) x1 = w - 1;
    int y0 = (int)floorf(miny);
    if (y0 < 0) y0 = 0;
    int y1 = (int)ceilf(maxy);
    if (y1 > h - 1) y1 = h - 1;
    if (x0 > x1 || y0 > y1) return;

    const float v0x = b.x - a.x, v0y = b.y - a.y;
    const float v1x = c.x - a.x, v1y = c.y - a.y;
    const float d00 = v0x * v0x + v0y * v0y;
    const float d01 = v0x * v1x + v0y * v1y;
    const float d11 = v1x * v1x + v1y * v1y;
    const float denom = d00 * d11 - d01 * d01;
    if (denom == 0.0f) return;
    const float inv = 1.0f / denom;

    const float ax = a.x, ay = a.y;
    const float az = a.z, bz = b.z, cz = c.z;
    const float ai = ity[t * 3 + 0];
    const float bi = ity[t * 3 + 1];
    const float ci = ity[t * 3 + 2];

    for (int py = y0; py <= y1; ++py) {
        const float vy = ((float)py + 0.5f) - ay;
        unsigned long long* row = pix + (size_t)py * (size_t)w;
        for (int px = x0 + (int)threadIdx.x; px <= x1; px += (int)blockDim.x) {
            const float vx = ((float)px + 0.5f) - ax;
            const float d20 = vx * v0x + vy * v0y;
            const float d21 = vx * v1x + vy * v1y;
            const float vb = (d11 * d20 - d01 * d21) * inv;
            const float wc = (d00 * d21 - d01 * d20) * inv;
            const float ua = 1.0f - vb - wc;
            if (ua < 0.0f || vb < 0.0f || wc < 0.0f) continue;

            const float z  = ua * az + vb * bz + wc * cz;
            const float it = ua * ai + vb * bi + wc * ci;
            const uint32_t col = shade_px(base, it);

            const unsigned long long key =
                ((unsigned long long)__float_as_uint(z) << 32) | (unsigned long long)col;
            atomicMax(&row[px], key);
        }
    }
}

__global__ void resolve_kernel(const unsigned long long* __restrict__ pix,
                               uint32_t* __restrict__ out,
                               int n, uint32_t bg) {
    const int i = blockIdx.x * blockDim.x + threadIdx.x;
    if (i >= n) return;
    const unsigned long long p = pix[i];
    out[i] = (p == 0ULL) ? bg : (uint32_t)(p & 0xFFFFFFFFULL);
}

static void ak_free_mesh() {
    if (g_pos)  { cudaFree(g_pos);  g_pos = nullptr; }
    if (g_nrm)  { cudaFree(g_nrm);  g_nrm = nullptr; }
    if (g_clip) { cudaFree(g_clip); g_clip = nullptr; }
    if (g_ity)  { cudaFree(g_ity);  g_ity = nullptr; }
    g_ntri = 0;
}

AK_API int akkee_init(int w, int h) {
    if (w <= 0 || h <= 0 || w > 16384 || h > 16384) {
        return ak_msg("akkee_init: bad framebuffer dimensions");
    }

    int dev = 0;
    cudaError_t e = cudaGetDevice(&dev);
    if (e != cudaSuccess) return ak_fail("cudaGetDevice", e);

    if (!g_have_device) {
        cudaDeviceProp prop;
        e = cudaGetDeviceProperties(&prop, dev);
        if (e != cudaSuccess) return ak_fail("cudaGetDeviceProperties", e);
        snprintf(g_info, sizeof(g_info), "%s (sm_%d%d, %d MB)",
                 prop.name, prop.major, prop.minor, (int)(prop.totalGlobalMem >> 20));
        g_have_device = true;
    }

    if (g_w == w && g_h == h && g_pix != nullptr && g_out != nullptr) return 0;

    if (g_pix) { cudaFree(g_pix); g_pix = nullptr; }
    if (g_out) { cudaFree(g_out); g_out = nullptr; }
    g_w = g_h = 0;

    const size_t npix = (size_t)w * (size_t)h;

    e = cudaMalloc((void**)&g_pix, npix * sizeof(unsigned long long));
    if (e != cudaSuccess) return ak_fail("cudaMalloc(pixels)", e);

    e = cudaMalloc((void**)&g_out, npix * sizeof(uint32_t));
    if (e != cudaSuccess) {
        cudaFree(g_pix);
        g_pix = nullptr;
        return ak_fail("cudaMalloc(out)", e);
    }

    e = cudaMemset(g_pix, 0, npix * sizeof(unsigned long long));
    if (e != cudaSuccess) {
        cudaFree(g_pix); g_pix = nullptr;
        cudaFree(g_out); g_out = nullptr;
        return ak_fail("cudaMemset", e);
    }

    g_w = w;
    g_h = h;
    return 0;
}

AK_API int akkee_upload_mesh(const float* pos, const float* nrm, int ntri) {
    if (pos == nullptr || nrm == nullptr || ntri <= 0) {
        return ak_msg("akkee_upload_mesh: empty mesh");
    }

    ak_free_mesh();

    const size_t ncorner = (size_t)ntri * 3;
    const size_t bytes = ncorner * 3 * sizeof(float);

    cudaError_t e;

    e = cudaMalloc((void**)&g_pos, bytes);
    if (e != cudaSuccess) { ak_free_mesh(); return ak_fail("cudaMalloc(pos)", e); }

    e = cudaMalloc((void**)&g_nrm, bytes);
    if (e != cudaSuccess) { ak_free_mesh(); return ak_fail("cudaMalloc(nrm)", e); }

    e = cudaMalloc((void**)&g_clip, ncorner * sizeof(float4));
    if (e != cudaSuccess) { ak_free_mesh(); return ak_fail("cudaMalloc(clip)", e); }

    e = cudaMalloc((void**)&g_ity, ncorner * sizeof(float));
    if (e != cudaSuccess) { ak_free_mesh(); return ak_fail("cudaMalloc(ity)", e); }

    e = cudaMemcpy(g_pos, pos, bytes, cudaMemcpyHostToDevice);
    if (e != cudaSuccess) { ak_free_mesh(); return ak_fail("cudaMemcpy(pos)", e); }

    e = cudaMemcpy(g_nrm, nrm, bytes, cudaMemcpyHostToDevice);
    if (e != cudaSuccess) { ak_free_mesh(); return ak_fail("cudaMemcpy(nrm)", e); }

    g_ntri = ntri;
    return 0;
}

AK_API int akkee_render(const float* mvp, const float* light, float ambient,
                        uint32_t base, uint32_t bg, uint32_t* out) {
    if (g_pix == nullptr || g_out == nullptr || g_w <= 0 || g_h <= 0) {
        return ak_msg("akkee_render: akkee_init was not called");
    }
    if (g_pos == nullptr || g_nrm == nullptr || g_ntri <= 0) {
        return ak_msg("akkee_render: mesh is not uploaded");
    }
    if (mvp == nullptr || light == nullptr || out == nullptr) {
        return ak_msg("akkee_render: null argument");
    }

    const int nverts = g_ntri * 3;
    const int npix = g_w * g_h;

    cudaError_t e = cudaMemset(g_pix, 0, (size_t)npix * sizeof(unsigned long long));
    if (e != cudaSuccess) return ak_fail("cudaMemset", e);

    AkMat4 mat;
    for (int k = 0; k < 16; ++k) mat.m[k] = mvp[k];

    const int vsBlocks = (nverts + AK_BLOCK - 1) / AK_BLOCK;
    vs_kernel<<<vsBlocks, AK_BLOCK>>>(g_pos, g_nrm, mat, light[0], light[1], light[2],
                                      ambient, nverts, g_w, g_h, g_clip, g_ity);

    raster_kernel<<<g_ntri, 64>>>(g_clip, g_ity, g_ntri, g_w, g_h, base, g_pix);

    const int resolveBlocks = (npix + AK_BLOCK - 1) / AK_BLOCK;
    resolve_kernel<<<resolveBlocks, AK_BLOCK>>>(g_pix, g_out, npix, bg);

    e = cudaGetLastError();
    if (e != cudaSuccess) return ak_fail("kernel launch", e);

    e = cudaDeviceSynchronize();
    if (e != cudaSuccess) return ak_fail("cudaDeviceSynchronize", e);

    e = cudaMemcpy(out, g_out, (size_t)npix * sizeof(uint32_t), cudaMemcpyDeviceToHost);
    if (e != cudaSuccess) return ak_fail("cudaMemcpy(out)", e);

    return 0;
}

AK_API int akkee_device_info(char* buf, int n) {
    if (buf == nullptr || n <= 0) return -1;
    if (!g_have_device) {
        buf[0] = 0;
        return -1;
    }
    snprintf(buf, (size_t)n, "%s", g_info);
    return 0;
}

AK_API int akkee_last_error(char* buf, int n) {
    if (buf == nullptr || n <= 0) return -1;
    snprintf(buf, (size_t)n, "%s", g_err);
    return 0;
}

AK_API void akkee_shutdown(void) {
    ak_free_mesh();
    if (g_pix) { cudaFree(g_pix); g_pix = nullptr; }
    if (g_out) { cudaFree(g_out); g_out = nullptr; }
    g_w = g_h = 0;
    g_have_device = false;
    g_info[0] = 0;
    cudaDeviceReset();
}

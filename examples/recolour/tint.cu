// Set HSV hue while keeping both ends of the source channel range.
__device__ float channel(float h)
{
    if (h >= 6.0f) h -= 6.0f;
    return fminf(1.0f, fmaxf(0.0f, fabsf(h - 3.0f) - 1.0f));
}

__device__ uchar4 tint(uchar4 p, unsigned char alpha, float hue)
{
    if (!alpha) return p;
    float lo = min(p.x, min(p.y, p.z));
    float span = max(p.x, max(p.y, p.z)) - lo;
    float a = alpha / 255.0f;
    float h = 6.0f * hue;
    p.x = __float2uint_rn(p.x + a * (lo + span * channel(h) - p.x));
    p.y = __float2uint_rn(p.y + a * (lo + span * channel(h + 4) - p.y));
    p.z = __float2uint_rn(p.z + a * (lo + span * channel(h + 2) - p.z));
    return p;
}

// Discard isolated matches on reflective surfaces. Do not extend the mask
// into a pixel that had no material evidence of its own.
extern "C" __global__ void denoise(
    unsigned char *dst, int w, int h, const unsigned char *src,
    const uchar4 *photo, int width, int left, int top)
{
    int x = blockIdx.x * blockDim.x + threadIdx.x;
    int y = blockIdx.y * blockDim.y + threadIdx.y;
    if (x >= w || y >= h) return;
    int k = y * w + x;
    dst[k] = 0;
    if (!src[k]) return;

    // A few levels of JPEG colour noise can look saturated on a black tyre.
    uchar4 p = photo[(top + y) * width + left + x];
    int lo = min(p.x, min(p.y, p.z));
    int span = max(p.x, max(p.y, p.z)) - lo;
    float chroma = __saturatef((span - max(18, lo / 6)) / 6.0f);

    int matches = 0;
    for (int j = max(0, y - 10); j <= min(h - 1, y + 10); ++j)
        for (int i = max(0, x - 10); i <= min(w - 1, x + 10); ++i)
            matches += src[j * w + i] >= 180;

    float mean = matches / 441.0f;
    // Allow faint highlights in the middle of a large patch of paint.
    chroma = fmaxf(chroma, __saturatef((mean - 0.70f) / 0.20f));
    float support = __saturatef((mean - 0.24f) / 0.17f);
    dst[k] = __float2uint_rn(chroma * support * min(255, 4 * src[k]));
}

extern "C" __global__ void recolour(
    uchar4 *dst, int width, int height, const uchar4 *src, const unsigned char *mask,
    int left, int top, int w, int h, float hue)
{
    int x = blockIdx.x * blockDim.x + threadIdx.x;
    int y = blockIdx.y * blockDim.y + threadIdx.y;
    if (x >= width || y >= height) return;
    int k = y * width + x;
    int u = x - left, v = y - top;
    bool inside = u >= 0 && v >= 0 && u < w && v < h;
    dst[k] = inside ? tint(src[k], mask[v * w + u], hue) : src[k];
}

__device__ uchar4 average(const uchar4 *src, int x, int y, int width, int height)
{
    int4 sum = {};
    int n = 0;
    for (int j = y; j < min(y + 3, height); ++j) {
        for (int i = x; i < min(x + 3, width); ++i) {
            uchar4 p = src[j * width + i];
            sum.x += p.x;
            sum.y += p.y;
            sum.z += p.z;
            sum.w += p.w;
            ++n;
        }
    }
    return make_uchar4((sum.x + n/2) / n, (sum.y + n/2) / n,
                       (sum.z + n/2) / n, (sum.w + n/2) / n);
}

extern "C" __global__ void compare(
    uchar4 *dst, int w, int h, const uchar4 *before, const uchar4 *after, int width, int height)
{
    int x = blockIdx.x * blockDim.x + threadIdx.x;
    int y = blockIdx.y * blockDim.y + threadIdx.y;
    if (x >= w || y >= h) return;
    int k = y * 2 * w + x;
    dst[k] = average(before, x * 3, y * 3, width, height);
    dst[k + w] = average(after, x * 3, y * 3, width, height);
}

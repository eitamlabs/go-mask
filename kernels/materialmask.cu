#include <stddef.h>

namespace {

__device__ __forceinline__ float clampUnit(float value)
{
    if (value < 0.0f) {
        return 0.0f;
    }
    if (value > 1.0f) {
        return 1.0f;
    }
    return value;
}

__device__ __forceinline__ float smoothStep(float nearValue, float farValue, float value)
{
    float numerator = value - nearValue;
    float denominator = farValue - nearValue;
    float t = numerator / denominator;
    t = clampUnit(t);
    float square = t * t;
    float twice = 2.0f * t;
    float curve = 3.0f - twice;
    return square * curve;
}

__device__ __forceinline__ float maxValue(float a, float b)
{
    return a > b ? a : b;
}

__device__ __forceinline__ float minValue(float a, float b)
{
    return a < b ? a : b;
}

__device__ __forceinline__ void hueSaturation(
    float r, float g, float b, float *hue, float *saturation)
{
    float high = maxValue(r, maxValue(g, b));
    float low = minValue(r, minValue(g, b));
    float delta = high - low;
    float h = 0.0f;
    if (delta >= 0.00001f) {
        if (high == r) {
            h = g - b;
            h = h / delta;
        } else if (high == g) {
            h = b - r;
            h = h / delta;
            h = h + 2.0f;
        } else {
            h = r - g;
            h = h / delta;
            h = h + 4.0f;
        }
        h = h / 6.0f;
        if (h < 0.0f) {
            h = h + 1.0f;
        }
    }
    float s = 0.0f;
    if (high > 0.00001f) {
        s = delta / high;
    }
    *hue = h;
    *saturation = s;
}

__device__ __forceinline__ unsigned char quantize(float value)
{
    value = clampUnit(value);
    float scaled = value * 255.0f;
    return static_cast<unsigned char>(scaled);
}

__device__ __forceinline__ int clampIndex(int value, int maximum)
{
    if (value < 0) {
        return 0;
    }
    if (value > maximum) {
        return maximum;
    }
    return value;
}

template <bool horizontal, bool maximum>
__device__ __forceinline__ void extrema(
    const unsigned char *src, int srcPitch,
    unsigned char *dst, int dstPitch,
    int radius, int width, int height)
{
    int x = static_cast<int>(blockIdx.x * blockDim.x + threadIdx.x);
    int y = static_cast<int>(blockIdx.y * blockDim.y + threadIdx.y);
    if (x >= width || y >= height) {
        return;
    }

    unsigned char value = maximum ? 0 : 255;
    for (int offset = -radius; offset <= radius; ++offset) {
        int sampleX = horizontal ? clampIndex(x + offset, width - 1) : x;
        int sampleY = horizontal ? y : clampIndex(y + offset, height - 1);
        unsigned char candidate = src[static_cast<size_t>(sampleY) * srcPitch + sampleX];
        if (maximum ? candidate > value : candidate < value) {
            value = candidate;
        }
    }
    dst[static_cast<size_t>(y) * dstPitch + x] = value;
}

}  // namespace

extern "C" __global__ void materialCues(
    const unsigned char *src, int srcPitch,
    unsigned char *foreground, int foregroundPitch,
    unsigned char *color, int colorPitch,
    unsigned char *evidence, int evidencePitch,
    float backgroundR, float backgroundG, float backgroundB,
    float materialHue,
    float backgroundNear, float backgroundFar,
    float hueNear, float hueFar,
    float saturationNear, float saturationFull,
    int roiX, int roiY, int roiWidth, int roiHeight)
{
    int u = static_cast<int>(blockIdx.x * blockDim.x + threadIdx.x);
    int v = static_cast<int>(blockIdx.y * blockDim.y + threadIdx.y);
    if (u >= roiWidth || v >= roiHeight) {
        return;
    }

    int x = roiX + u;
    int y = roiY + v;
    const unsigned char *pixel = src + static_cast<size_t>(y) * srcPitch + x * 4;
    float r = static_cast<float>(pixel[0]) / 255.0f;
    float g = static_cast<float>(pixel[1]) / 255.0f;
    float b = static_cast<float>(pixel[2]) / 255.0f;
    float a = static_cast<float>(pixel[3]) / 255.0f;

    float dr = r - backgroundR;
    float dg = g - backgroundG;
    float db = b - backgroundB;
    float rr = dr * dr;
    float gg = dg * dg;
    float bb = db * db;
    float sum = (rr + gg) + bb;
    float mean = sum / 3.0f;
    float distance = sqrtf(mean);
    float foregroundValue = smoothStep(backgroundNear, backgroundFar, distance);
    foregroundValue = foregroundValue * a;

    float hue;
    float saturation;
    hueSaturation(r, g, b, &hue, &saturation);
    float difference = hue - materialHue;
    if (difference < 0.0f) {
        difference = -difference;
    }
    float wrapped = 1.0f - difference;
    float hueDistance = wrapped < difference ? wrapped : difference;
    float hueSupport = 1.0f - smoothStep(hueNear, hueFar, hueDistance);
    float saturationSupport = smoothStep(saturationNear, saturationFull, saturation);
    float colorValue = hueSupport * saturationSupport;
    float evidenceValue = foregroundValue * colorValue;

    foreground[static_cast<size_t>(v) * foregroundPitch + u] = quantize(foregroundValue);
    color[static_cast<size_t>(v) * colorPitch + u] = quantize(colorValue);
    evidence[static_cast<size_t>(v) * evidencePitch + u] = quantize(evidenceValue);
}

extern "C" __global__ void r8MaxH(
    const unsigned char *src, int srcPitch,
    unsigned char *dst, int dstPitch,
    int radius, int width, int height)
{
    extrema<true, true>(src, srcPitch, dst, dstPitch, radius, width, height);
}

extern "C" __global__ void r8MaxV(
    const unsigned char *src, int srcPitch,
    unsigned char *dst, int dstPitch,
    int radius, int width, int height)
{
    extrema<false, true>(src, srcPitch, dst, dstPitch, radius, width, height);
}

extern "C" __global__ void r8MinH(
    const unsigned char *src, int srcPitch,
    unsigned char *dst, int dstPitch,
    int radius, int width, int height)
{
    extrema<true, false>(src, srcPitch, dst, dstPitch, radius, width, height);
}

extern "C" __global__ void r8MinV(
    const unsigned char *src, int srcPitch,
    unsigned char *dst, int dstPitch,
    int radius, int width, int height)
{
    extrema<false, false>(src, srcPitch, dst, dstPitch, radius, width, height);
}

extern "C" __global__ void r8Feather(
    const unsigned char *src, int srcPitch,
    unsigned char *dst, int dstPitch,
    int radius,
    int roiX, int roiY, int roiWidth, int roiHeight,
    int frameWidth, int frameHeight)
{
    int u = static_cast<int>(blockIdx.x * blockDim.x + threadIdx.x);
    int v = static_cast<int>(blockIdx.y * blockDim.y + threadIdx.y);
    if (u >= roiWidth || v >= roiHeight) {
        return;
    }

    int x = roiX + u;
    int y = roiY + v;
    unsigned int sum = 0;
    for (int offsetY = -radius; offsetY <= radius; ++offsetY) {
        int sampleY = clampIndex(y + offsetY, frameHeight - 1);
        for (int offsetX = -radius; offsetX <= radius; ++offsetX) {
            int sampleX = clampIndex(x + offsetX, frameWidth - 1);
            sum += src[static_cast<size_t>(sampleY) * srcPitch + sampleX];
        }
    }
    unsigned int diameter = static_cast<unsigned int>(2 * radius + 1);
    unsigned int denominator = diameter * diameter;
    dst[static_cast<size_t>(v) * dstPitch + u] =
        static_cast<unsigned char>(sum / denominator);
}

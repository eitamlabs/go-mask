// Average pre-cleanup material support within each 4 by 4 crop tile.
extern "C" __global__ void materialSupport(
    const unsigned char *src, int pitch, int width, int height, unsigned char *dst)
{
    int x = blockIdx.x * blockDim.x + threadIdx.x;
    int y = blockIdx.y * blockDim.y + threadIdx.y;
    int left = x * 4, top = y * 4;
    if (left >= width || top >= height) return;
    int right = min(left + 4, width), bottom = min(top + 4, height);
    unsigned int sum = 0;
    for (int row = top; row < bottom; ++row) {
        for (int col = left; col < right; ++col) {
            sum += src[row * pitch + col];
        }
    }
    dst[y * ((width + 3) / 4) + x] = sum / ((right - left) * (bottom - top));
}

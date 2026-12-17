using Word = unsigned long long;

namespace {

// Both kernels use 128 threads per block.
template <bool minimum>
__device__ Word reduce(Word value)
{
    __shared__ Word values[128];
    int t = threadIdx.x;
    values[t] = value;
    for (int step = blockDim.x / 2; step > 0; step /= 2) {
        __syncthreads();
        if (t < step) {
            Word a = values[t], b = values[t + step];
            values[t] = minimum ? min(a, b) : a + b;
        }
    }
    __syncthreads();
    Word result = values[0];
    __syncthreads();
    return result;
}

}  // namespace

// Packed reference samples precede the current crop with its search margin.
extern "C" __global__ void shiftScores(
    const uchar4 *pixels, int columns, int count, int stride, int side, Word *scores)
{
    int index = blockIdx.x;
    int channel = index - side * side;
    if (channel >= 0) {
        // The last three blocks measure reference contrast, one per channel.
        Word sum = 0, squares = 0;
        const unsigned char *bytes = reinterpret_cast<const unsigned char *>(pixels);
        for (int i = threadIdx.x; i < count; i += blockDim.x) {
            Word v = bytes[4 * i + channel];
            sum += v;
            squares += v * v;
        }
        sum = reduce<false>(sum);
        squares = reduce<false>(squares);
        if (threadIdx.x == 0) {
            scores[index] = count * squares - sum * sum;
        }
        return;
    }

    int x = index % side, y = index / side;
    int pitch = (columns - 1) * stride + side;
    const uchar4 *current = pixels + count + y * pitch + x;
    unsigned int sad = 0;
    for (int i = threadIdx.x; i < count; i += blockDim.x) {
        uchar4 a = pixels[i];
        uchar4 b = current[((i / columns) * pitch + i % columns) * stride];
        sad += abs(a.x - b.x) + abs(a.y - b.y) + abs(a.z - b.z);
    }
    Word score = reduce<false>(sad);
    if (threadIdx.x == 0) {
        // Order by SAD, Manhattan distance, then row and column.
        int motion = abs(x - side / 2) + abs(y - side / 2);
        scores[index] = (score << 32) | (motion << 16) | index;
    }
}

extern "C" __global__ void shiftPeaks(const Word *scores, int side, Word *result)
{
    int count = side * side;
    Word best = ~0ULL;
    for (int i = threadIdx.x; i < count; i += blockDim.x) {
        best = min(best, scores[i]);
    }
    best = reduce<true>(best);
    int index = best & 0xffff;
    int x = index % side, y = index / side;

    Word second = ~0ULL;
    for (int i = threadIdx.x; i < count; i += blockDim.x) {
        if (abs(i % side - x) > 1 || abs(i / side - y) > 1) {
            second = min(second, scores[i]);
        }
    }
    second = reduce<true>(second);
    if (threadIdx.x == 0) {
        result[0] = scores[count] + scores[count + 1] + scores[count + 2];
        result[1] = index;
        result[2] = best >> 32;
        result[3] = second >> 32;
    }
}

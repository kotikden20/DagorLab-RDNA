
    uint labPack(int4 a)
    {
      uint4 b = (uint4)a & 255u;
      return b.x | (b.y<<8) | (b.z<<16) | (b.w<<24);
    }
    float labQuant(float4 samples, int4 weights, int weightSum)
    {
      int4 q = int4(round(saturate(samples)*255.0)) - 128;
      uint packedQ=labPack(q), packedW=labPack(weights);
      int d = 128 * weightSum;
#if defined(__SHADER_TARGET_MAJOR) && (__SHADER_TARGET_MAJOR > 6 || (__SHADER_TARGET_MAJOR == 6 && __SHADER_TARGET_MINOR >= 4)) && !defined(__spirv__)
      d = dot4add_i8packed(packedQ, packedW, d);
#else
      [unroll] for(int j=0;j<4;j++)
        d += (asint(packedQ << (24-8*j)) >> 24) * int((packedW >> (8*j)) & 127u);
#endif
      return float(d) * (1.0 / 255.0);
    }

    float3 labRow(float4 a, float4 b, float4 w)
    {
      int4 wi=int4(round(saturate(w)*127.0));
      int count=wi.x+wi.y+wi.z+wi.w;
      float x=labQuant(a,wi,count);
      float y=(float)dot((half4)b,(half4)wi);
      return float3(x,y,float(count))*(1.0/127.0);
    }

StructuredBuffer<float4> src : register(t0);
RWStructuredBuffer<float3> dst : register(u0);
[numthreads(64,1,1)]
void main(uint3 id: SV_DispatchThreadID) {
 uint i=id.x; dst[i]=labRow(src[3*i],src[3*i+1],src[3*i+2]);
}

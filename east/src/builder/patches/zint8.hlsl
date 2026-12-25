    uint labPack(int4 a)
    {
      uint4 b=(uint4)a & 255u;
      return b.x | (b.y<<8) | (b.z<<16) | (b.w<<24);
    }
    float3 labRow(float4 a, float4 b, float4 w)
    {
      int4 wi=(int4)round(saturate(w)*127.0);
      int4 qa=(int4)round(saturate(a)*255.0)-128;
      int4 qb=(int4)round(saturate(b)*255.0)-128;
      int count=wi.x+wi.y+wi.z+wi.w;
      int bias=128*count;
#if defined(__SHADER_TARGET_MAJOR) && (__SHADER_TARGET_MAJOR > 6 || (__SHADER_TARGET_MAJOR == 6 && __SHADER_TARGET_MINOR >= 4)) && !defined(__spirv__)
      uint pw=labPack(wi);
      int x=dot4add_i8packed(labPack(qa),pw,bias);
      int y=dot4add_i8packed(labPack(qb),pw,bias);
#else
      int4 ax=qa*wi, by=qb*wi;
      int x=bias+ax.x+ax.y+ax.z+ax.w;
      int y=bias+by.x+by.y+by.z+by.w;
#endif
      return float3(float(x)*(1.0/32385.0),float(y)*(1.0/32385.0),float(count)*(1.0/127.0));
    }

StructuredBuffer<float4> src : register(t0);
RWStructuredBuffer<float3> dst : register(u0);
[numthreads(64,1,1)]
void main(uint3 id: SV_DispatchThreadID){uint i=id.x; dst[i]=labRow(src[3*i+0],src[3*i+1],src[3*i+2]);}

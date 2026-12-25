    float3 labRow(half4 a, half4 b, half4 w)
    {
      half2 h0 = half2(a.x,b.x)*w.x + half2(a.y,b.y)*w.y;
      half2 h1 = half2(a.z,b.z)*w.z + half2(a.w,b.w)*w.w;
      half2 sw = w.xy+w.zw;
      return float3((float2)(h0+h1), (float)(sw.x+sw.y));
    }

StructuredBuffer<float4> src : register(t0);
RWStructuredBuffer<float3> dst : register(u0);
[numthreads(64,1,1)]
void main(uint3 id: SV_DispatchThreadID){uint i=id.x; dst[i]=labRow((half4)src[3*i+0],(half4)src[3*i+1],(half4)src[3*i+2]);}

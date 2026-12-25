
    float3 labRow(float4 a, float4 b, float4 w)
    {
      half4 h=(half4)w;
      return float3((float)dot((half4)a,h),(float)dot((half4)b,h),(float)dot(h,half4(1,1,1,1)));
    }

StructuredBuffer<float4> src : register(t0);
RWStructuredBuffer<float3> dst : register(u0);
[numthreads(64,1,1)]
void main(uint3 id: SV_DispatchThreadID) {
 uint i=id.x; dst[i]=labRow(src[3*i],src[3*i+1],src[3*i+2]);
}

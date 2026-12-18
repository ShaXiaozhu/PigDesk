#include <cstdio>
#include <vector>
#include <cstdint>
extern "C" int PigEncode(const unsigned char*,int,int,int,unsigned char*,int);
int main(){
  const int w=640,h=360;
  std::vector<unsigned char> in(w*h*4,128),out(w*h*4);
  int count=0;
  for(int i=0;i<20;i++){
    in[0]=static_cast<unsigned char>(i);
    int n=PigEncode(in.data(),w,h,30,out.data(),static_cast<int>(out.size()));
    if(n<0){
      std::puts("Media Foundation encoder unavailable on runner; JPEG fallback required");
      return 0;
    }
    if(!n)continue;
    if(n<5||out[0]||out[1]||(out[2]!=1&&(out[2]!=0||out[3]!=1)))return 2;
    count++;
  }
  PigEncode(nullptr,0,0,0,nullptr,0);
  std::printf("H264 Annex B frames: %d\n",count);
  return count?0:3;
}

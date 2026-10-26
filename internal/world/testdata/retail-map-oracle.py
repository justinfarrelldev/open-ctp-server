#!/usr/bin/env python3
"""Rebuild the independent C++ oracles used by retail_plugins_test.go.

Uses the checked-in ORIGINAL scalar function bodies, not the Go port. Requires
Python 3 and a C++17 compiler. Two documented Geometric memory/coordinate bugs
are corrected identically to the server; all other scalar code is unchanged.
"""
from pathlib import Path
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[3]
SOURCE = ROOT / "ctp2/ctp2_source_code/ctp2_code/mapgen"
HEADER = r"""
#include <cstdint>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <cmath>
#include <algorithm>
#include <vector>
using sint8=int8_t; using sint16=int16_t; using sint32=int; using BOOL=int;
#define TRUE 1
#define FALSE 0
#define S_OK 0
#define STDMETHODIMP int
using std::min; using std::max;
struct IC3Rand { uint32_t state=123; int calls=0;
 int Next(int n){ ++calls; state=1664525u*state+1013904223u; return (state>>1)%n; }
};
// All eleven retail presets have zero faults. The parser rejects nonzero faults.
class FaultGenerator { public: void AddRef(){} void Release(){delete this;}
 void Generate(sint8*,int,int,IC3Rand*,const double*,int){} };
class Geometric { public:
 sint8 *m_map,*m_usedmap; int m_width,m_height,m_border,m_nsBorder;
 int m_minSubContinents,m_maxSubContinents;
 double m_subContinentSizeCoeff,m_subContinentHeightCoeff; IC3Rand *m_randgen;
 void RaiseRectangle(int,int,int,int,int); void RaiseCircle(int,int,int,int,int);
 void FixSeaFloor(sint8*,int,int); void GenerateSubContinent(int,int,int,int,int);
 int Generate(sint8*,int,int,IC3Rand*,const double*,int);
};
class Crater { public: int Generate(sint8*,int,int,IC3Rand*,const double*,int); };
class PlasmaGenerator2 { public: int Generate(sint8*,int,int,IC3Rand*,const double*,int); };
"""
MAIN = r"""
uint64_t digest(const std::vector<sint8>& map){
 uint64_t hash=14695981039346656037ull;
 for(auto v:map){hash^=uint8_t(int(v)+128);hash*=1099511628211ull;}
 return hash;
}
int main(){
 double settings[14]={25,3,5,5,8,10,4,8,0.6,0.6,15,0,1.0,5};
 IC3Rand r; std::vector<sint8> map(26*52); Geometric g;
 g.Generate(map.data(),26,52,&r,settings,14);
 printf("geometric %llu calls %d\n",(unsigned long long)digest(map),r.calls);
 IC3Rand c; double filter[2]={100,5}; Crater crater;
 crater.Generate(map.data(),26,52,&c,filter,2);
 printf("crater %llu calls %d\n",(unsigned long long)digest(map),c.calls);
 for(double roughness:{0.05,0.95}){
  IC3Rand p; std::vector<sint8> plasma(5*7); PlasmaGenerator2 generator;
  generator.Generate(plasma.data(),5,7,&p,&roughness,1);
  printf("plasma %.2f: ",roughness);
  for(auto value:plasma) printf("%d,",int(value)); puts("");
 }
}
"""

def body(filename, start):
    text = (SOURCE / filename).read_text()
    return text[text.index(start):]

geo = body("Geometric.cpp", "void Geometric::RaiseRectangle")
# Original center modulo used rectangle width/height instead of world dimensions.
for old, new in (("while(centerx >= width)", "while(centerx >= outwidth)"),
                 ("centerx -= width;", "centerx -= outwidth;"),
                 ("while(centery >= height)", "while(centery >= outheight)"),
                 ("centery -= height;", "centery -= outheight;")):
    geo = geo.replace(old, new)
# Normalization delta and extrema must not overflow a signed byte.
for name in ("minContinentHeight", "maxContinentHeight", "delta = 127 - maxContinentHeight"):
    geo = geo.replace("sint8 " + name, "sint32 " + name)
cpp = (HEADER + geo + body("Crater.cpp", "STDMETHODIMP Crater::Generate")
       + body("PlasmaGen2.cpp", "sint8 Rand1") + MAIN)
with tempfile.TemporaryDirectory(prefix="ctp2-map-oracle-") as temp:
    source = Path(temp) / "oracle.cpp"
    executable = Path(temp) / "oracle"
    source.write_text(cpp)
    subprocess.run(["g++", "-std=c++17", str(source), "-o", str(executable)], check=True)
    subprocess.run([str(executable)], check=True)

// Echo. Film coordinates: y up, one unit is half the image height.
using C = float3;
__device__ C operator+(C a,C b){return C{a.x+b.x,a.y+b.y,a.z+b.z};}
__device__ C operator*(C a,float s){return C{a.x*s,a.y*s,a.z*s};}
__device__ C operator*(C a,C b){return C{a.x*b.x,a.y*b.y,a.z*b.z};}
__device__ C& operator+=(C& a,C b){a=a+b;return a;}
__device__ float sat(float x){return fminf(1,fmaxf(0,x));}
__device__ float sm(float a,float b,float x){float s=sat((x-a)/(b-a));return s*s*(3-2*s);}
__device__ float sq(float a){return a*a;}
__device__ float ga(float a){return expf(-a*a);}
__device__ float glow(float a,float w){return 1/(1+sq(a/w));}
__device__ float frac(float x){return x-floorf(x);}
__device__ C mix(C a,C b,float t){return a*(1-t)+b*t;}
__device__ float rnd(int a,int b){
    unsigned s=unsigned(a)*92837111u+unsigned(b)*689287499u;
    s=(s^(s>>16))*0x7feb352du; s=(s^(s>>15))*0x846ca68bu;
    return float(s^(s>>16))*2.3283064e-10f;
}
__device__ void rot(float& x,float& y,float a){
    float c,s; sincosf(a,&s,&c);float p=x*c-y*s;y=x*s+y*c;x=p;
}
__device__ float noise(float x,float y){
    int i=int(floorf(x)),j=int(floorf(y)); x=sm(0,1,x-i); y=sm(0,1,y-j);
    return ((1-x)*rnd(i,j)+x*rnd(i+1,j))*(1-y)+((1-x)*rnd(i,j+1)+x*rnd(i+1,j+1))*y;
}
__device__ float fb(float x,float y,int n=5){
    float a=0,w=.51f;
    for(int j=0;j<n;j++){a+=noise(x,y)*w;float p=x*1.64f-y*1.24f;y=x*1.24f+y*1.64f+19;x=p;w*=.51f;}
    return a;
}
__device__ float dust(float x,float y,float n,float t){
    x*=n;y*=n;int i=int(floorf(x)),j=int(floorf(y));float s=rnd(i,j);
    float a=frac(x)-.13f-.74f*rnd(j+29,i), b=frac(y)-.13f-.74f*rnd(i+311,j);
    float d=(a*a+b*b)/sq(.0021f*n+.011f*s);
    return (.5f+.48f*cosf(t*1.7f+s*70))*s*s*s*(expf(-d)+.14f*expf(-d*.087f));
}
__device__ C flare(float x,float y,C col,float k){
    float r=hypotf(x,y);
    return col*(glow(r,.026f)*1.9f+glow(r,.14f)*.22f+glow(y,.002f)*ga(x*3.3f)*.52f)*k+
           C{1,.91f,.78f}*(ga(r*74)*k*2);
}
__device__ C eclipse(float x,float y,float t){
    float r=hypotf(x,y),a=atan2f(y,x), lens=r-.457f;
    float z=.17f+.055f*cosf(t*.78f);
    float bend=sm(.91f,-.08f,y)*.4f*expf(-sq(x*1.96f));
    float h=y-bend;
    float rad=hypotf(x,h/z);
    float n=fb(rad*4,3*sin(a)-t*.48f);
    float k=fb(rad*112,atan2f(h/z,x)*2-t*2,4);
    float ring=sm(.24f,.55f,rad)*sm(1.9f,.64f,rad);
    C col=mix(C{.085f,.29f,1.2f},C{1.62f,.56f,.19f},sm(-.94f,.68f,x+.4f*n));
    C c=col*(ring*(.13f+4.1f*k*k)*(.25f+n)*glow(h,.18f));
    c+=col*(glow(lens,.044f)*.45f+glow(lens,.005f)*1.23f+glow(lens,.18f)*.18f);
    c+=C{1,.72f,.44f}*glow(y-bend,.012f)*ga(x*1.04f);
    return c*sm(-.022f,.007f,lens)+col*(.34f*glow(y+.135f-.06f*x*x,.02f)*ga(x));
}
__device__ C iris(float x,float y,float t,int id,C col){
    float r=hypotf(x,y),a=atan2f(y,x),z=0;
    float q=a*3+t*2.1f;
    for(int j=0;j<6;j++){
        float radius=.409f+j*.037f;
        float k=a*(j+4)+(j%2?1:-1)*t*(1+j*.19f);
        float arc=sm(-.47f,.41f,sinf(k));
        float d=r-radius;
        z+=arc*(.16f*glow(d,.029f)+.94f*glow(d,.0019f));
        z+=sm(.87f,.99f,cosf((j+1)*42*a+t*2))*ga(d*81)*(.26f+arc*.74f);
    }
    float wave=.735f+.081f*sinf(a*5+t*1.47f)+.06f*cosf(a*3-t);
    if(id==2){
        // Ten folded blades, one per individual first place in this snapshot.
        float phase=a*10-t*1.19f+r*6;
        wave=.661f+.092f*cosf(phase);
        float facets=sm(.33f,.75f,r)*sm(.98f,.73f,r);
        z+=facets*(.31f+.27f*cosf(phase)+.18f*sq(cosf(phase*6)));
        z+=glow(r-.7f,.005f)*.83f;
        z+=sm(.962f,1,cosf(phase))*glow(r-.78f,.103f)*1.55f;
    }
    z+=glow(r-wave,.043f)*(.26f+.44f*sq(sin(q)))+glow(r-wave,.0028f)*.92f;
    z+=.48f*glow(r-.49f,.144f)*sq(sin(q*.99f));
    float theta=1.3f*t+.47f;
    C c=col*z+flare(x-.577f*cosf(theta),y-.577f*sinf(theta),col,1.34f);
    float speed=1.8f+.27f*sin(t);
    float streaks=sm(.88f,1,noise(a*155,12))*ga((frac(r*.53f-t*.29f)-.5f)*7);
    c+=col*streaks*sm(.66f,1.15f,r)*speed;
    return c;
}
__device__ C silk(float x,float y,float t){
    rot(x,y,t*.24f);
    float r=hypotf(x,y),a=atan2f(y,x),j=a*7+1.4f*sin(t+r*4)+r*4;
    C c={0,0,0};
    for(int i=0;i<7;i++){
        float u=i/6.f, p=j+u*3.5f+t*.4f;
        float d=r-(.43f+.23f*cosf(p)+.17f*u+.099f*sin(2*p-t));
        C shade=mix(C{.16f,.49f,1.4f},C{1.2f,.18f,.40f},.5f+.5f*cosf(p*.99f+3*u));
        c+=shade*((glow(d,.003f)*.71f+glow(d,.047f)*(.12f+.12f*sin(d*490+4*p)))*(.6f+.38f*cos(p)));
    }
    return c+flare(x,y,C{1,.44f,.16f},1.3f);
}
__device__ C stage(float x,float y,float t,int id){
    C ice={.12f,.63f,1.38f},amber={1.51f,.64f,.16f};
    C tone=(id==2||id==8)?amber:ice;
    float enter=sm(1.22f,-.2f,t),z=1+.44f*enter;
    float cx=id==1||id==2?-.97f:.835f, u=(x-cx)/z,v=(y-.025f)/z;
    C c={.008f,.016f,.045f};
    c+=tone*(.092f*ga(hypotf(u,v)*1.18f));
    if(id==0){
        rot(u,v,.39f-.076f*t);
        c+=eclipse(u,v,t)*sm(-1.3f,.06f,x);
    } else if(id==1||id==2){
        float safe=sm(-.04f,-.41f,x)*(.12f+.88f*sm(.58f,.4f,y));
        c+=iris(u,v+.15f,t,id,tone)*safe;
    } else if(id==3){
        float k=hypotf(u,v),a=atan2f(v,u);
        c+=ice*(.12f+.23f*fb(2*u+t*.14f,4*v))*glow(k-.36f,.21f);
        c+=C{.12f,1.1f,.83f}*(.78f*glow(k-.31f+.046f*sin(6*a-t*1.65f),.009f)+.26f*glow(k-.28f,.09f));
    } else if(id==5){
        c+=silk(u,v,t)*sm(-.51f,.08f,x);
    } else if(id==6){
        float ax=x-1.16f,ay=y-.51f;
        float r=hypotf(ax,ay),a=atan2f(ay,ax);
        float sphere=sqrtf(sat(1-sq(r/.81f)));
        float lat=asinf(sat(.5f+.5f*(ay-.29f*ax)/.88f)*2-1)*22;
        float lon=atan2f(ax+.29f*ay,sphere)*22-t*4.4f;
        float mesh=glow(sin(lat),.13f)+glow(sin(lon),.12f);
        float dots=glow(sin(lat),.22f)*glow(sin(lon),.22f);
        float band=glow(r-.805f,.044f)*.54f+glow(r-.808f,.003f)*.95f;
        float cell=sm(.29f,.73f,fb(lon*.075f,lat*.11f));
        float halo=band*(.58f+.36f*sin(a*4+t))+.41f*glow(r-.85f,.164f);
        c+=mix(C{.28f,.15f,1},C{.09f,1,.77f},.5f+.5f*sin(a+t))*(halo+
            (mesh*.21f+dots*.72f+.27f*cell)*sm(.814f,.796f,r))*(.19f+.76f*sm(.05f,.57f,y));
    } else if(id==7){
        // Multiplexed traces pass through two right-angle bends into a data bus.
        float a=x*11+2.16f*sat(3*y+1.8f)-3.1f*sat(3*y-.59f)+19;
        float h=rnd(floorf(a),2),s=frac((y*1.32f-t*.64f)*(.56f+h)+h*87);
        float d=frac(a)-.5f;
        float trace=glow(d,.025f)*(.26f+2*sq(s)*sq(s))+.23f*glow(d,.13f)*s;
        float point=glow(d,.118f)*glow(s-.98f,.009f);
        c+=mix(ice,C{.11f,1,.54f},h)*(trace+1.43f*point)*(.12f+.63f*sm(.1f,.71f,x)*sm(-.31f,.56f,y));
    } else if(id==8){
        for(int j=0;j<14;j++){
            float k=j/14.f;
            float yy=y+.91f-.09f*sin(x*3.5f+t+k*2)-.19f*cos(x*1.9f+k*2+t*.7f)-.12f*k;
            float light=ga((x-1.57f*sin(.96f*t+k))*.89f);
            c+=mix(amber,C{.34f,.28f,1.33f},k*k)*(.13f+.65f*light)*
               (.45f*glow(yy,.003f)+.06f*glow(yy,.059f))*(.29f+.71f*sm(-.51f,.59f,x));
        }
        float caustic=glow(sin(2*x+3*y+.41f*t)+.46f*sin(x*2-y+t),.163f);
        c+=amber*sm(.11f,1,y)*caustic*.49f;
    }
    if(id==4){
        float d=-.46f-y+.066f*cos(x*2-t*.3f),depth=.29f/(.091f+fabsf(d));
        float plane=sm(-.18f,.09f,d);
        float grid=glow(frac(depth*3.2f+t*.59f)-.5f,.041f)+glow(frac((x+.11f*t)*depth*3)-.5f,.047f);
        c+=tone*(plane*grid*.16f+.073f*glow(d,.14f))*sm(-.35f,.31f,x);
        for(int j=0;j<8;j++){
            float dy=y-.74f+.31f*cosf(x*1.64f+t*.69f+j*.14f)+.04f*j;
            c+=tone*glow(dy,.004f)*(.18f*sm(.03f,1.35f,x));
        }
    }
    float stars=dust(x+t*.012f,y,17,t)+dust(x,y+t*.045f,8,t)*.67f;
    c+=C{.76f,.85f,1}*(stars*(.4f+.4f*sm(.55f,1.4f,fabsf(x))));
    float sweep=glow(y-.12f-.21f*x,.012f)*ga(x-cx);
    c+=tone*sweep*.91f*ga(t*2.79f);
    return c*(1-.73f*sm(.69f,.94f,y));
}
__device__ unsigned char tone(float a){return 255*sat(1-expf(-1.35f*fmaxf(0,a)));}
extern "C" __global__ void paint(uchar4* dst, int id, float t){
    int i=blockIdx.x*16+threadIdx.x,j=blockIdx.y*16+threadIdx.y;
    if(j>=1080)return;
    float x=(i-959.5f)/540,y=(539.5f-j)/540;
    C c=stage(x,y,t,id);
    dst[j*1920+i]=make_uchar4(tone(c.x),tone(c.y),tone(c.z),255);
}

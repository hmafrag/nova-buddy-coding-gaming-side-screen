using System;
using System.Collections;
using System.Collections.Generic;
using System.Globalization;
using System.IO;
using System.Reflection;
using System.Text;
using System.Threading;

// Read-only sensor helper. No sockets, HTTP, user input, or hardware controls.
class NovaSensor {
 static readonly string Root = AppDomain.CurrentDomain.BaseDirectory;
 static object Get(object obj, string name) { return obj.GetType().GetProperty(name).GetValue(obj, null); }
 static void Call(object obj, string name) { obj.GetType().GetMethod(name, Type.EmptyTypes).Invoke(obj, null); }
 static void Log(Exception e) {
  try { string p=Path.Combine(Root,"sensor.log"); if(File.Exists(p)&&new FileInfo(p).Length>262144) File.Delete(p); File.AppendAllText(p,DateTime.UtcNow.ToString("o")+" "+e.ToString()+Environment.NewLine); } catch {}
 }
 static string Number(int n) { return n<0?"null":n.ToString(CultureInfo.InvariantCulture); }
 static void Publish(int cpu,int gpu,bool error) {
  string p=Path.Combine(Root,"readings.json"), tmp=p+".tmp";
  string json="{\"CPU\":"+Number(cpu)+",\"GPU\":"+Number(gpu)+",\"UpdatedAt\":\""+DateTime.UtcNow.ToString("o",CultureInfo.InvariantCulture)+"\",\"Error\":\""+(error?"sensor error":"")+"\"}";
  File.WriteAllText(tmp,json,new UTF8Encoding(false));
  if(File.Exists(p)) File.Replace(tmp,p,null); else File.Move(tmp,p);
 }
 static void Visit(object hw, string inherited, ref int cpu,List<int> nvidia,List<int> amd) {
  string kind=Get(hw,"HardwareType").ToString();
  if(kind=="Cpu"||kind=="GpuNvidia"||kind=="GpuAmd"||kind=="GpuIntel") inherited=kind;
  Call(hw,"Update");
  foreach(object s in (IEnumerable)Get(hw,"Sensors")) {
   if(Get(s,"SensorType").ToString()!="Temperature") continue;
   object value=Get(s,"Value"); if(value==null) continue;
   double v=Convert.ToDouble(value,CultureInfo.InvariantCulture);
   if(Double.IsNaN(v)||Double.IsInfinity(v)||v<0||v>150) continue;
   int n=(int)Math.Round(v,MidpointRounding.AwayFromZero); string name=Get(s,"Name").ToString();
   if(inherited=="Cpu"&&String.Equals(name,"CPU Package",StringComparison.OrdinalIgnoreCase)) cpu=Math.Max(cpu,n);
   if(String.Equals(name,"GPU Core",StringComparison.OrdinalIgnoreCase)) { if(inherited=="GpuNvidia") nvidia.Add(n); else if(inherited=="GpuAmd") amd.Add(n); }
  }
  foreach(object sub in (IEnumerable)Get(hw,"SubHardware")) Visit(sub,inherited,ref cpu,nvidia,amd);
 }
 static int Main() {
  // Single instance, including if task is accidentally started again.
  bool created; using(Mutex mutex=new Mutex(true,"Global\\NOVA-Sensor-v1",out created)) {
   if(!created) return 0;
   try {
    object computer=null;
    try {
     Assembly a=Assembly.LoadFrom(Path.Combine(Root,"LibreHardwareMonitorLib.dll"));
     Type t=a.GetType("LibreHardwareMonitor.Hardware.Computer",true);
     computer=Activator.CreateInstance(t);
     t.GetProperty("IsCpuEnabled").SetValue(computer,true,null);
     t.GetProperty("IsGpuEnabled").SetValue(computer,true,null);
     Call(computer,"Open");
     while(true) {
      try {
       int cpu=-1; List<int> nv=new List<int>(), amd=new List<int>();
       foreach(object hw in (IEnumerable)Get(computer,"Hardware")) Visit(hw,"",ref cpu,nv,amd);
       int gpu=nv.Count==1?nv[0]:(nv.Count==0&&amd.Count==1?amd[0]:-1);
       Publish(cpu,gpu,false);
      } catch(Exception e) { Log(e); try { Publish(-1,-1,true); } catch {} }
      Thread.Sleep(2000);
     }
    } finally { if(computer!=null) try { Call(computer,"Close"); } catch {} }
   } catch(Exception e) { Log(e); try { Publish(-1,-1,true); } catch {} return 1; }
  }
 }
}

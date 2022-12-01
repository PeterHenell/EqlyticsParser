//using System;
//using System.IO;
//using System.Linq;

//namespace App.Pipelines
//{
//    internal class FileConsumer
//    {
//        static int i = 0;

//        public static Action<string[]> Consume = (s) => {
//            var path = @"c:\temp\output\test.json";
//            //var lines = from line in s
//            //          where line != null
//            //          select line;
//            //File.WriteAllLines(path, lines);
//            using (var writer = new StreamWriter(path, true))
//                foreach (var a in s)
//                {
//                    if (a != null)
//                    {
//                        writer.WriteLine(a);
//                    }
//                }
//        };
//    }
//}
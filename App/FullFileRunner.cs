//using System;
//using System.Collections.Generic;
//using System.IO;
//using System.Linq;
//using System.Threading.Tasks;
//using CommandLine;
//using Services;

//namespace App
//{
//    public class FullFileRunner
//    {
//        public static async Task<int> RunFullParse(FullOptions opts)
//        {
//            try
//            {
//                PlayerActionFormatter formatter =
//                    opts.TypeOfOutput == "json"
//                        ? PlayerActionFormatter.GetJsonFormatter()
//                        : PlayerActionFormatter.GetCsvFormatter();
                
//                FileConsumer fileConsumer =
//                    new FileConsumer(opts.OutputFilePath, formatter);

//                CombatParser combatParser =
//                    new CombatParser(opts.CombatTimeoutSeconds);
//                var ps =
//                    new ActionParseService(opts.PlayerName,
//                        fileConsumer,
//                        combatParser);

//                using (var reader = new StreamReader(opts.LogFilePath))
//                {
//                    var lines = StreamLines(reader);
//                    await ps.Parse(lines);
//                }

//                return 0;
//            }
//            catch (System.Exception ex)
//            {
//                System.Console.WriteLine(ex.ToString());
//                return 1;
//            }
//        }

//        private static IEnumerable<string> StreamLines(TextReader reader)
//        {
//            string line;
//            while ((line = reader.ReadLine()) != null) yield return line;
//        }
//    }
//}

//using System.Collections.Generic;
//using System.IO;
//using System.Threading.Tasks;
//using Services;

//namespace Services
//{
//    public class FileSplitConsumer : IActionConsumer
//    {
//        private string outputPath;
//        private PlayerActionFormatter formatter;

//        public FileSplitConsumer(string outputPath, PlayerActionFormatter formatter)
//        {
//            this.outputPath = outputPath;
//            this.formatter = formatter;
//        }

//        public async Task Consume(IEnumerable<PlayerAction> actions)
//        {
//            await Task.Run(async () =>
//                {
//                   using (var healWriter = new StreamWriter(Path.Combine(outputPath, "Healing.csv")))
//                   using (var hitsWriter = new StreamWriter(Path.Combine(outputPath, "Hits.csv")))
//                   using (var lootWriter = new StreamWriter(Path.Combine(outputPath, "Loot.csv")))
//                    {
//                        foreach (var action in actions)
//                        {
//                            switch (action.ParseMatchType)
//                            {
//                                case ParseMatchTypes.Heal:
//                                    {
//                                        await healWriter.WriteLineAsync(formatter.Format(action));
//                                        break;
//                                    }
//                                case ParseMatchTypes.Hit:
//                                case ParseMatchTypes.Miss:
//                                case ParseMatchTypes.Skill:
//                                    {
//                                        await hitsWriter.WriteLineAsync(formatter.Format(action));
//                                        break;
//                                    }
//                                case ParseMatchTypes.Loot:
//                                    {
//                                        await lootWriter.WriteLineAsync(formatter.Format(action));
//                                        break;
//                                    }
//                                case ParseMatchTypes.ParseFailed:
//                                    {
//                                        // File.AppendAllText(Path.Combine(outputPath, "FailedParse.csv"), PlayerActionFormatter.FormatCsv(action));
//                                        break;
//                                    }
//                            }
//                        }
//                        await healWriter.FlushAsync();
//                        await hitsWriter.FlushAsync();
//                        await lootWriter.FlushAsync();
//                    }
//                });
//        }
//    }
//}
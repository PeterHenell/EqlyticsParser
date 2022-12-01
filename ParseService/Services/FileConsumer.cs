//using System.Collections.Generic;
//using System.IO;
//using System.Threading.Tasks;
//using Services;

//namespace Services
//{
//    public class FileConsumer : IActionConsumer
//    {
//        private readonly string outputPath;
//        private readonly PlayerActionFormatter formatter;

//        public FileConsumer(string outputfilePath, PlayerActionFormatter formatter)
//        {
//            this.outputPath = outputfilePath;
//            this.formatter = formatter;
//        }

//        public async Task Consume(IEnumerable<PlayerAction> actions)
//        {
//            await Task.Run(async () =>
//                {
//                    using (var writer = new StreamWriter(outputPath))
//                    using (var failWriter = new StreamWriter(outputPath.Replace("EqEvents", "ParseFailed")))
//                    {
//                        foreach (var action in actions)
//                        {
//                            if (action.ParseMatchType != ParseMatchTypes.ParseFailed)
//                                await writer.WriteLineAsync(formatter.Format(action));
//                            else
//                                await failWriter.WriteLineAsync(formatter.Format(action));
//                        }
//                        await writer.FlushAsync();
//                        await failWriter.FlushAsync();
//                    }
//                });
//        }
//    }
//}
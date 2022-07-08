using System;
using System.Collections.Generic;
using System.IO;
using System.Linq;
using System.Threading.Tasks;
using CommandLine;
using Services;

namespace App
{
    public class TailRunner
    {
        public static async Task<int> RunWithTail(TailOptions opts)
        {
            await Task
                .Run(async () =>
                {
                    LogWatcher watcher = new LogWatcher();
                    var callbacks = ConfigureCallbacks(opts);

                    watcher.RegisterParserCallbacks (callbacks);

                    watcher.Watch(opts.LogFilePath);
                });
            return 0;
        }

        private static List<ParserBase> ConfigureCallbacks(TailOptions opts)
        {
            var list = new List<ParserBase>();

            list.Add(new RaidRoosterService(opts.RootDirectory));
            list
                .Add(new ActionParseService(opts.PlayerName,
                    new FileSplitConsumer(opts.OutputDirectory,
                        PlayerActionFormatter.GetCsvFormatter()),
                    new CombatParser(opts.CombatTimeoutSeconds)));

            //list.Add(new ActionParseService(opts.PlayerName, new PubSubConsumer("eqlogparse", "eqevents"), new CombatParser(opts.CombatTimeoutSeconds)));
            return list;
        }
    }
}

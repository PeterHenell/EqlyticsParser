using EqParseModels.Models;
using LogParserService.Components.Consumers;
using LogParserService.Components.MiddleLayer;
using LogParserService.Components.Parsing;
using LogParserService.Components.Producers;
using LogParserService.Components.RaidServices;
using LogParserService.Components.Transformers;
using System.Threading.Tasks.Dataflow;

namespace LogParserService.Components
{
    public class LogParserPipeline
    {
        private string playerName;
        private RoosterService roosterService;
        private FixActors actorFixer;
        private AFKMeasure afkmeasurer;
        private MarkPlayerActions markPlayerActions;

        public LogParserPipeline(string playerName, RoosterService roosterService)
        {
            this.playerName = playerName;
            this.roosterService = roosterService;
            this.actorFixer = new FixActors(playerName);
            this.afkmeasurer = new AFKMeasure();
            this.markPlayerActions = new MarkPlayerActions(roosterService);
        }

        public PlayerAction ProcessLine(string line)
        {
            var ap = ActionParser.Parse(line);
            ap = actorFixer.FixActorAndTarget(ap);
            ap = markPlayerActions.MarkIsPlayer(ap);
            ap = afkmeasurer.Update(ap);
            ap = SequenceIdAssigner.Assign(ap);
            ap = CompatParser.AssignCombatID(ap);

            return ap;
        }
    }
}

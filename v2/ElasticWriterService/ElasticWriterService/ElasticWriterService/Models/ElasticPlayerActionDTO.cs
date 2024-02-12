using ElasticService;

namespace ElasticWriterService.Models
{
    public class ElasticPlayerActionDTO
    {
        public long ActionSequence { get; private set; }
        public string? ActingActor { get; private set; }
        public string? TargetActor { get; private set; }
        public string Action { get; private set; }
        public int? Amount { get; private set; }
        public string? Extra { get; private set; }
        public DateTime EventOccuredAt { get; private set; }
        public string? Skill { get; private set; }
        public int? UnrealizedAmount { get; private set; }
        public string? Type { get; private set; }
        public string? What { get; private set; }
        public string? CombatId { get; private set; }
        public string ActionId { get; private set; }
        public bool? ActingActorIsPlayer { get; private set; }
        public bool? TargetActorIsPlayer { get; private set; }
        public string? ParseMatchType { get; private set; }

        public static ElasticPlayerActionDTO FromLogLineRequest(LogLineRequest request)
        {
            return new ElasticPlayerActionDTO
            {
                ActionSequence = request.ActionSequence.Value,
                ActingActor = request.ActingActor,
                Action = request.Action,
                TargetActor = request.TargetActor,
                Amount = request.Amount,
                Extra = request.Extra,
                EventOccuredAt = request.EventOccuredAt.ToDateTime(),
                Skill = request.Skill,
                UnrealizedAmount = request.UnrealizedAmount,
                Type = request.Type,
                What = request.What,
                CombatId = request.CombatId,
                ActionId = request.ActionId,
                ActingActorIsPlayer = request.ActingActorIsPlayer,
                TargetActorIsPlayer = request.TargetActorIsPlayer,
                ParseMatchType = request.ParseMatchType
            };
        }
    }
}

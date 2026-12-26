# WI-030 — Vérifier l’accès au forfait Claude depuis Maki

## Objectif

Déterminer si Maki peut consommer les limites de l’abonnement Claude de l’utilisateur sans récupérer ses identifiants, engager de frais API ni céder la maîtrise du contexte et des outils.

## Périmètre

Produire une courte note de décision pour l’auteur. Étude documentaire uniquement, sans installation, connexion, lecture de configuration personnelle ni requête d’inférence. L’intégration directe de l’API (WI-031 et WI-032) est indépendante.

- Distinguer les limites du forfait, l’usage supplémentaire payant et les [crédits API de certains abonnements](https://platform.claude.com/docs/en/about-claude/api-credits-for-subscribers). Ces derniers restent liés à une organisation Console et relèvent du WI-031.
- Confronter les [règles d’authentification](https://code.claude.com/docs/en/legal-and-compliance) aux [conditions de consommation du forfait](https://support.claude.com/en/articles/15036540-use-the-claude-agent-sdk-with-your-claude-plan). Vérifier ce qui est permis pour un harnais distribué, pas seulement pour l’utilisateur de Claude Code.
- Examiner notamment le [binaire officiel non modifié en mode non interactif](https://code.claude.com/docs/en/cli-reference). Vérifier les plateformes prises en charge, le choix du modèle, la source de facturation effective, le flux, l’annulation et les mesures disponibles.

## Contraintes

Ne pas proposer de connexion Claude.ai gérée par Maki, de récupération des jetons de Claude Code ni d’imitation du client officiel. Une [connexion d’identité](https://platform.claude.com/docs/en/manage-claude/oauth-apps/sign-in-with-claude) ne prouve pas un droit d’inférence.

Confronter chaque voie au [cadrage](../../CADRAGE.md) et à [`agent.Provider`](../../internal/agent/agent.go). Vérifier si Maki peut empêcher tout accès implicite au projet, chargement d’instructions locales, exécution d’outil, historique parallèle ou persistance de la conversation. Identifier ce que l’intermédiaire ajoute au prompt.

Si l’usage par Maki n’est pas clairement autorisé, si la facturation ne peut pas être maîtrisée ou si une garantie du harnais manque, bloquer le WI-033. Une délégation à un autre agent demanderait une décision d’architecture distincte.

## Validation technique — Agent

- Citer les sources officielles consultées et leur date de consultation. Séparer faits établis, hypothèses et points à faire confirmer par Anthropic.
- Retracer deux tours, un `/clear` et deux lignes redirigées. Examiner les cas d’une clé API également configurée, d’une session expirée et d’un forfait épuisé. Pour chacun, préciser qui reçoit le prompt et ce qui peut être débité.

## Acceptation fonctionnelle — Auteur de Maki

- Lire la note : je peux distinguer la consommation du forfait de celle des crédits API et identifier la preuve disponible pour chacune.
- Examiner les scénarios : je peux déterminer qui contrôle les messages, les outils et la facturation, ou identifier la garantie manquante.
- Lire la conclusion : je peux retenir une voie documentée ou arrêter l’étude. Accepter la note n’autorise pas le WI-033.

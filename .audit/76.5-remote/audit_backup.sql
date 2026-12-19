--
-- PostgreSQL database dump
--

\restrict JRMmjD1Noc9Ci7VkZJrlRYHCqyjsVyRE3GLwV5y0wQS9d2sW3UMkNUMtbomiU8y

-- Dumped from database version 16.16
-- Dumped by pg_dump version 16.16

SET statement_timeout = 0;
SET lock_timeout = 0;
SET idle_in_transaction_session_timeout = 0;
SET client_encoding = 'UTF8';
SET standard_conforming_strings = on;
SELECT pg_catalog.set_config('search_path', '', false);
SET check_function_bodies = false;
SET xmloption = content;
SET client_min_messages = warning;
SET row_security = off;

SET default_tablespace = '';

SET default_table_access_method = heap;

--
-- Name: audit_log; Type: TABLE; Schema: public; Owner: postgres
--

CREATE TABLE public.audit_log (
    seq bigint NOT NULL,
    occurred_at timestamp with time zone NOT NULL,
    recorded_at timestamp with time zone DEFAULT clock_timestamp() NOT NULL,
    actor text NOT NULL,
    action text NOT NULL,
    detail text NOT NULL,
    prev_hash character(64) NOT NULL,
    hash character(64) NOT NULL
);


ALTER TABLE public.audit_log OWNER TO postgres;

--
-- Name: audit_log_seq_seq; Type: SEQUENCE; Schema: public; Owner: postgres
--

CREATE SEQUENCE public.audit_log_seq_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


ALTER SEQUENCE public.audit_log_seq_seq OWNER TO postgres;

--
-- Name: audit_log_seq_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: postgres
--

ALTER SEQUENCE public.audit_log_seq_seq OWNED BY public.audit_log.seq;


--
-- Name: audit_log seq; Type: DEFAULT; Schema: public; Owner: postgres
--

ALTER TABLE ONLY public.audit_log ALTER COLUMN seq SET DEFAULT nextval('public.audit_log_seq_seq'::regclass);


--
-- Data for Name: audit_log; Type: TABLE DATA; Schema: public; Owner: postgres
--

COPY public.audit_log (seq, occurred_at, recorded_at, actor, action, detail, prev_hash, hash) FROM stdin;
1	2026-12-18 14:15:01+00	2026-12-18 17:00:47.569612+00	ops-li	开户	客户 C9001 开立 I 类户，证件已核验	0000000000000000000000000000000000000000000000000000000000000000	80943acef00855572057612bfcdb2a0b2eb598e827b4afe53dd7add545c0c4d0
2	2026-12-18 14:18:30+00	2026-12-18 17:00:47.573634+00	ops-li	限额变更	C9001 单笔限额 50000→20000，附审批单 SP-771	80943acef00855572057612bfcdb2a0b2eb598e827b4afe53dd7add545c0c4d0	b42b6dd3d9448317ceb1db64a53846e26a70d60c22916436dd0ebeba4c0d421b
3	2026-12-18 14:21:12+00	2026-12-18 17:00:47.573695+00	ops-wang	手工调账	内部户 2002 转入 10000 元，双人复核：ops-zhao	b42b6dd3d9448317ceb1db64a53846e26a70d60c22916436dd0ebeba4c0d421b	0ebd3280cb451130e83f17c6c47db1a00aa47103bb05935379e1509646f24232
4	2026-12-18 14:25:40+00	2026-12-18 17:00:47.573737+00	ops-zhao	复核	同意调账凭证 CZ-012，核对原始流水 P03	0ebd3280cb451130e83f17c6c47db1a00aa47103bb05935379e1509646f24232	04ae038a936840eb596013429bf0bf197b1ebdc8d6e41a73e712a32509de04e2
5	2026-12-18 14:31:05+00	2026-12-18 17:00:47.573773+00	ops-li	导出	导出 T 日流水 1200 条，用途：监管报送	04ae038a936840eb596013429bf0bf197b1ebdc8d6e41a73e712a32509de04e2	7907e70f09ecb49fd22fc7b83eb7a5031f8bd140a80ec98bc39267e11e85f37a
\.


--
-- Name: audit_log_seq_seq; Type: SEQUENCE SET; Schema: public; Owner: postgres
--

SELECT pg_catalog.setval('public.audit_log_seq_seq', 5, true);


--
-- Name: audit_log audit_log_pkey; Type: CONSTRAINT; Schema: public; Owner: postgres
--

ALTER TABLE ONLY public.audit_log
    ADD CONSTRAINT audit_log_pkey PRIMARY KEY (seq);


--
-- Name: audit_log trg_audit_append_only; Type: TRIGGER; Schema: public; Owner: postgres
--

CREATE TRIGGER trg_audit_append_only BEFORE DELETE OR UPDATE ON public.audit_log FOR EACH ROW EXECUTE FUNCTION public.audit_append_only();


--
-- Name: audit_log trg_audit_chain_bi; Type: TRIGGER; Schema: public; Owner: postgres
--

CREATE TRIGGER trg_audit_chain_bi BEFORE INSERT ON public.audit_log FOR EACH ROW EXECUTE FUNCTION public.audit_chain_bi();


--
-- Name: audit_log trg_audit_no_truncate; Type: TRIGGER; Schema: public; Owner: postgres
--

CREATE TRIGGER trg_audit_no_truncate BEFORE TRUNCATE ON public.audit_log FOR EACH STATEMENT EXECUTE FUNCTION public.audit_append_only();


--
-- Name: TABLE audit_log; Type: ACL; Schema: public; Owner: postgres
--

GRANT SELECT,INSERT ON TABLE public.audit_log TO app_role;


--
-- Name: SEQUENCE audit_log_seq_seq; Type: ACL; Schema: public; Owner: postgres
--

GRANT SELECT,USAGE ON SEQUENCE public.audit_log_seq_seq TO app_role;


--
-- PostgreSQL database dump complete
--

\unrestrict JRMmjD1Noc9Ci7VkZJrlRYHCqyjsVyRE3GLwV5y0wQS9d2sW3UMkNUMtbomiU8y

